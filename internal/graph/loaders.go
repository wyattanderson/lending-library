package graph

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/vikstrous/dataloadgen"

	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/store"
)

type loaderKey struct{}

type loaders struct {
	asOf       func() int64
	overview   func() (*model.WorkshopOverview, error)
	categories *dataloadgen.Loader[int64, *model.Category]
	equipment  *dataloadgen.Loader[int64, *model.Equipment]
	members    *dataloadgen.Loader[int64, *model.Member]
	loans      *dataloadgen.Loader[int64, *model.Loan]
	activities *dataloadgen.Loader[int64, *model.LendingActivity]
	current    *dataloadgen.Loader[int64, *model.Loan]
	active     *dataloadgen.Loader[int64, []store.Loan]
	counts     *dataloadgen.Loader[int64, int32]

	mu        sync.Mutex
	histories map[historyPage]*dataloadgen.Loader[int64, *model.LoanConnection]
}

func loadersFor(ctx context.Context) *loaders { return ctx.Value(loaderKey{}).(*loaders) }

// Keep SQLite IN lists bounded and avoid the default 16ms wait at every level.
func batch[T any](
	fetch func(context.Context, []int64) (map[int64]T, error),
) *dataloadgen.Loader[int64, T] {
	return dataloadgen.NewMappedLoader(
		fetch,
		dataloadgen.WithBatchCapacity(500),
		dataloadgen.WithWait(time.Millisecond),
	)
}

// sqlc's IN queries can return rows in any order and omit missing keys.
func byID[R, T any](
	query func(context.Context, []int64) ([]R, error),
	convert func(R) (int64, T),
) *dataloadgen.Loader[int64, T] {
	return batch(func(ctx context.Context, ids []int64) (map[int64]T, error) {
		rows, err := query(ctx, ids)
		if err != nil {
			return nil, err
		}
		out := make(map[int64]T, len(rows))
		for _, row := range rows {
			id, value := convert(row)
			out[id] = value
		}
		return out, nil
	})
}

func withLoaders(ctx context.Context, s *store.Store) context.Context {
	// Subscription responses can wait for an event before resolving any fields.
	asOf := sync.OnceValue(func() int64 { return time.Now().UnixMicro() })
	l := &loaders{
		asOf: asOf,
		categories: byID(
			s.CategoriesByIDs,
			func(c store.Category) (int64, *model.Category) { return c.ID, category(c) },
		),
		equipment: byID(
			s.EquipmentByIDs,
			func(e store.Equipment) (int64, *model.Equipment) { return e.ID, equipment(e) },
		),
		members: byID(
			s.MembersByIDs,
			func(m store.Member) (int64, *model.Member) { return m.ID, member(m) },
		),
		overview: sync.OnceValues(func() (*model.WorkshopOverview, error) {
			return readOverview(ctx, s, asOf())
		}),
		activities: byID(
			s.ActivitiesByIDs,
			func(a store.LendingActivity) (int64, *model.LendingActivity) { return a.ID, activity(a) },
		),
		counts: byID(
			s.ActiveLoanCountsByMemberIDs,
			func(c store.ActiveLoanCountsByMemberIDsRow) (int64, int32) {
				return c.MemberID, int32(c.ActiveLoanCount)
			},
		),
		histories: make(map[historyPage]*dataloadgen.Loader[int64, *model.LoanConnection]),
	}
	l.loans = byID(s.LoansByIDs, func(row store.Loan) (int64, *model.Loan) {
		return row.ID, l.cacheLoan(row)
	})
	l.current = byID(s.CurrentLoansByEquipmentIDs, func(row store.Loan) (int64, *model.Loan) {
		return row.EquipmentID, l.cacheLoan(row)
	})
	// Active loans are bounded by the workshop's five-loan limit.
	l.active = batch(func(ctx context.Context, ids []int64) (map[int64][]store.Loan, error) {
		rows, err := s.ActiveLoansByMemberIDs(ctx, ids)
		if err != nil {
			return nil, err
		}
		result := make(map[int64][]store.Loan, len(ids))
		for _, id := range ids {
			result[id] = nil
		}
		for _, row := range rows {
			result[row.MemberID] = append(result[row.MemberID], row)
		}
		for id, loans := range result {
			l.counts.Prime(id, int32(len(loans)))
		}
		return result, nil
	})
	return context.WithValue(ctx, loaderKey{}, l)
}

func (l *loaders) cacheLoan(row store.Loan) *model.Loan {
	v := loan(row, l.asOf())
	l.loans.Prime(row.ID, v)
	if !row.ReturnedAt.Valid {
		l.current.Prime(row.EquipmentID, v)
	}
	return v
}

func optional[T any](v *T, err error) (*T, error) {
	if errors.Is(err, dataloadgen.ErrNotFound) {
		return nil, nil
	}
	return v, err
}

func lookup[T any](
	ctx context.Context,
	loader *dataloadgen.Loader[int64, *T],
	kind, id string,
) (*T, error) {
	key, ok := localID(id, kind)
	if !ok {
		return nil, nil
	}
	return optional(loader.Load(ctx, key))
}
