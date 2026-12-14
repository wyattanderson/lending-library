package graph

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"

	"github.com/99designs/gqlgen/graphql"

	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/store"
)

// Cursors retain both sort columns so the boundary row need not still match.
type page struct {
	first        int32
	id           sql.NullInt64
	name         string
	checkedOutAt int64
}

func cursor(kind string, id int64, key string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(globalID(kind, id) + ":" + key))
}

func parsePage(kind string, first int32, after *string) (page, error) {
	p := page{first: first}
	if first < 0 {
		return p, errors.New("first must be non-negative")
	}
	if after == nil {
		return p, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(*after)
	id, key, ok := strings.Cut(string(raw), ":")
	n, valid := localID(id, kind)
	if err != nil || !ok || !valid {
		return p, errors.New("invalid cursor")
	}
	p.id = sql.NullInt64{Int64: n, Valid: true}
	if kind == "loan" {
		p.checkedOutAt, err = strconv.ParseInt(key, 10, 64)
		if err != nil {
			return p, errors.New("invalid loan cursor")
		}
	} else {
		p.name = key
	}
	return p, nil
}

func (p page) limit() int64 { return int64(p.first) + 1 }

func edges[R, E any](p page, rows []R, edge func(R) (*E, string)) ([]*E, *model.PageInfo) {
	info := &model.PageInfo{HasNextPage: len(rows) > int(p.first), HasPreviousPage: p.id.Valid}
	result := make([]*E, min(len(rows), int(p.first)))
	for i := range result {
		item, c := edge(rows[i])
		result[i] = item
		if i == 0 {
			info.StartCursor = &c
		}
		info.EndCursor = &c
	}
	return result, info
}

func (r *Resolver) listEquipment(
	ctx context.Context,
	search, categoryID *string,
	availability *model.EquipmentAvailability,
	first int32,
	after *string,
) (*model.EquipmentConnection, error) {
	p, err := parsePage("equipment", first, after)
	if err != nil {
		return nil, err
	}
	args := store.ListEquipmentParams{AfterID: p.id, AfterName: p.name, PageSize: p.limit()}
	if search != nil {
		args.Search = *search
	}
	if availability != nil {
		args.Availability = string(*availability)
	}
	if categoryID != nil {
		id, ok := localID(*categoryID, "category")
		if !ok {
			return &model.EquipmentConnection{
				Edges:    []*model.EquipmentEdge{},
				PageInfo: &model.PageInfo{},
			}, nil
		}
		args.CategoryID = sql.NullInt64{Int64: id, Valid: true}
	}
	result := &model.EquipmentConnection{}
	if graphql.AnyFieldRequested(ctx, "edges", "pageInfo") {
		rows, err := r.store.ListEquipment(ctx, args)
		if err != nil {
			return nil, err
		}
		result.Edges, result.PageInfo = edges(
			p,
			rows,
			func(row store.Equipment) (*model.EquipmentEdge, string) {
				item := equipment(row)
				loadersFor(ctx).equipment.Prime(row.ID, item)
				c := cursor("equipment", row.ID, row.Name)
				return &model.EquipmentEdge{Cursor: c, Node: item}, c
			},
		)
	}
	if graphql.FieldRequested(ctx, "totalCount") {
		count, err := r.store.CountEquipment(
			ctx,
			store.CountEquipmentParams{
				Search:       args.Search,
				CategoryID:   args.CategoryID,
				Availability: args.Availability,
			},
		)
		if err != nil {
			return nil, err
		}
		result.TotalCount = int32(count)
	}
	return result, nil
}

func (r *Resolver) listMembers(
	ctx context.Context,
	search *string,
	first int32,
	after *string,
) (*model.MemberConnection, error) {
	p, err := parsePage("member", first, after)
	if err != nil {
		return nil, err
	}
	args := store.ListMembersParams{AfterID: p.id, AfterName: p.name, PageSize: p.limit()}
	if search != nil {
		args.Search = strings.TrimSpace(*search)
		args.MemberID.Int64, args.MemberID.Valid = localID(strings.ToLower(args.Search), "member")
	}
	result := &model.MemberConnection{}
	if graphql.AnyFieldRequested(ctx, "edges", "pageInfo") {
		rows, err := r.store.ListMembers(ctx, args)
		if err != nil {
			return nil, err
		}
		result.Edges, result.PageInfo = edges(
			p,
			rows,
			func(row store.Member) (*model.MemberEdge, string) {
				m := member(row)
				loadersFor(ctx).members.Prime(row.ID, m)
				c := cursor("member", row.ID, row.Name)
				return &model.MemberEdge{Cursor: c, Node: m}, c
			},
		)
	}
	if graphql.FieldRequested(ctx, "totalCount") {
		count, err := r.store.CountMembers(
			ctx,
			store.CountMembersParams{Search: args.Search, MemberID: args.MemberID},
		)
		if err != nil {
			return nil, err
		}
		result.TotalCount = int32(count)
	}
	return result, nil
}

func (l *loaders) loanPage(p page, rows []store.Loan, total int64) *model.LoanConnection {
	items, info := edges(p, rows, func(row store.Loan) (*model.LoanEdge, string) {
		c := cursor("loan", row.ID, strconv.FormatInt(row.CheckedOutAt, 10))
		return &model.LoanEdge{Cursor: c, Node: l.cacheLoan(row)}, c
	})
	return &model.LoanConnection{Edges: items, PageInfo: info, TotalCount: int32(total)}
}

func (r *Resolver) listLoans(
	ctx context.Context,
	filter model.LoanFilter,
	first int32,
	after *string,
) (*model.LoanConnection, error) {
	p, err := parsePage("loan", first, after)
	if err != nil {
		return nil, err
	}
	l := loadersFor(ctx)
	var rows []store.Loan
	if graphql.AnyFieldRequested(ctx, "edges", "pageInfo") {
		rows, err = r.store.ListLoans(
			ctx,
			store.ListLoansParams{
				LoanFilter: string(filter),
				AsOf:       l.asOf(),
				AfterID:    p.id,
				AfterTime:  p.checkedOutAt,
				PageSize:   p.limit(),
			},
		)
		if err != nil {
			return nil, err
		}
	}
	var total int64
	if graphql.FieldRequested(ctx, "totalCount") {
		total, err = r.store.CountLoans(
			ctx,
			store.CountLoansParams{LoanFilter: string(filter), AsOf: l.asOf()},
		)
		if err != nil {
			return nil, err
		}
	}
	return l.loanPage(p, rows, total), nil
}

func activeLoans(
	ctx context.Context,
	id int64,
	first int32,
	after *string,
) (*model.LoanConnection, error) {
	p, err := parsePage("loan", first, after)
	if err != nil {
		return nil, err
	}
	l := loadersFor(ctx)
	if !graphql.AnyFieldRequested(ctx, "edges", "pageInfo") {
		count, err := l.counts.Load(ctx, id)
		if err != nil {
			return nil, err
		}
		return &model.LoanConnection{TotalCount: count}, nil
	}
	rows, err := l.active.Load(ctx, id)
	if err != nil {
		return nil, err
	}
	total := len(rows)
	if p.id.Valid {
		for len(rows) > 0 && (rows[0].CheckedOutAt > p.checkedOutAt || rows[0].CheckedOutAt == p.checkedOutAt && rows[0].ID >= p.id.Int64) {
			rows = rows[1:]
		}
	}
	return l.loanPage(p, rows, int64(total)), nil
}

// Each distinct set of connection arguments gets its own batch. The indexed
// subqueries apply LIMIT per parent, even for long borrowing histories.
type historyPage struct {
	page
	byMember  bool
	wantRows  bool
	wantCount bool
}

func (r *Resolver) history(
	ctx context.Context,
	byMember bool,
	id int64,
	first int32,
	after *string,
) (*model.LoanConnection, error) {
	p, err := parsePage("loan", first, after)
	if err != nil {
		return nil, err
	}
	key := historyPage{
		page:      p,
		byMember:  byMember,
		wantRows:  graphql.AnyFieldRequested(ctx, "edges", "pageInfo"),
		wantCount: graphql.FieldRequested(ctx, "totalCount"),
	}
	l := loadersFor(ctx)
	l.mu.Lock()
	loader := l.histories[key]
	if loader == nil {
		loader = batch(
			func(ctx context.Context, ids []int64) (map[int64]*model.LoanConnection, error) {
				return key.fetch(ctx, r.store, l, ids)
			},
		)
		l.histories[key] = loader
	}
	l.mu.Unlock()
	return loader.Load(ctx, id)
}

func (p historyPage) fetch(
	ctx context.Context,
	s *store.Store,
	l *loaders,
	ids []int64,
) (map[int64]*model.LoanConnection, error) {
	grouped := make(map[int64][]store.Loan, len(ids))
	counts := make(map[int64]int64, len(ids))
	if p.wantRows {
		var rows []store.Loan
		var err error
		if p.byMember {
			rows, err = s.HistoryByMemberIDs(
				ctx,
				store.HistoryByMemberIDsParams{
					Ids:       ids,
					AfterID:   p.id,
					AfterTime: p.checkedOutAt,
					PageSize:  p.limit(),
				},
			)
		} else {
			rows, err = s.HistoryByEquipmentIDs(
				ctx,
				store.HistoryByEquipmentIDsParams{
					Ids:       ids,
					AfterID:   p.id,
					AfterTime: p.checkedOutAt,
					PageSize:  p.limit(),
				},
			)
		}
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			id := row.EquipmentID
			if p.byMember {
				id = row.MemberID
			}
			grouped[id] = append(grouped[id], row)
		}
	}
	if p.wantCount {
		if p.byMember {
			rows, err := s.LoanCountsByMemberIDs(ctx, ids)
			if err != nil {
				return nil, err
			}
			for _, row := range rows {
				counts[row.MemberID] = row.Total
			}
		} else {
			rows, err := s.LoanCountsByEquipmentIDs(ctx, ids)
			if err != nil {
				return nil, err
			}
			for _, row := range rows {
				counts[row.EquipmentID] = row.Total
			}
		}
	}
	result := make(map[int64]*model.LoanConnection, len(ids))
	for _, id := range ids {
		result[id] = l.loanPage(p.page, grouped[id], counts[id])
	}
	return result, nil
}
