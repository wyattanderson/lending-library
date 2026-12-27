package graph

import (
	"context"
	"errors"
	"time"

	"github.com/99designs/gqlgen/graphql"

	"github.com/wyattanderson/lending-library/internal/framework/batch"
	"github.com/wyattanderson/lending-library/internal/framework/identity"
	"github.com/wyattanderson/lending-library/internal/framework/loader"
	"github.com/wyattanderson/lending-library/internal/framework/relay"
	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/lending"
	"github.com/wyattanderson/lending-library/internal/store"
)

type loanResolver struct{ *resolverRoot }

func (r *resolverRoot) Loan() LoanResolver { return loanResolver{r} }

func loanFromRow(row store.Loan) *model.Loan {
	loan := &model.Loan{
		Record:       relay.NewRecord(row.ID),
		EquipmentID:  row.EquipmentID,
		MemberID:     row.MemberID,
		CheckedOutAt: time.UnixMicro(row.CheckedOutAt).UTC(),
		DueAt:        time.UnixMicro(row.DueAt).UTC(),
		Status:       model.LoanStatusActive,
	}
	if row.ReturnedAt.Valid {
		returned := time.UnixMicro(row.ReturnedAt.Int64).UTC()
		loan.ReturnedAt = &returned
		loan.Status = model.LoanStatusReturned
	}
	return loan
}

var loanByID = loader.NewIndexed(
	(*store.Queries).LoansByIDs,
	func(row store.Loan) (lending.LoanID, *model.Loan) {
		return row.ID, loanFromRow(row)
	},
)

var borrower = batch.By(memberByID, func(l *model.Loan) lending.MemberID {
	return l.MemberID
})

var loanEquipment = batch.By(equipmentByID, func(l *model.Loan) lending.EquipmentID {
	return l.EquipmentID
})

func (r loanResolver) Borrower(ctx context.Context, loan *model.Loan) (*model.Member, error) {
	return borrower.Load(ctx, r.db, loan)
}

func (r loanResolver) Equipment(ctx context.Context, loan *model.Loan) (*model.Equipment, error) {
	return loanEquipment.Load(ctx, r.db, loan)
}

// Use the same instant and SQLite precision for filters, counts and deferred fields.
func loanAsOf(ctx context.Context) int64 {
	return graphql.GetOperationContext(ctx).Stats.OperationStart.UnixMicro()
}

func (loanResolver) IsOverdue(ctx context.Context, loan *model.Loan) (bool, error) {
	return loan.ReturnedAt == nil && loan.DueAt.UnixMicro() < loanAsOf(ctx), nil
}

func (r queryResolver) Loan(ctx context.Context, id identity.NodeID) (*model.Loan, error) {
	loan, err := relay.LoadByNodeID(ctx, id, loanByID(ctx, r.db).Load)
	if errors.Is(err, loader.ErrNotFound) {
		return nil, nil
	}
	return loan, err
}

func (r queryResolver) Loans(
	ctx context.Context, filter model.LoanFilter, first int32, after *store.ListLoansCursor,
) (*model.LoanConnection, error) {
	page, err := newLoanPage(r.db, first, after)
	if err != nil {
		return nil, err
	}
	params := store.ListLoansParams{
		LoanFilter: filter.String(),
		AsOf:       loanAsOf(ctx),
		PageSize:   page.limit,
	}
	if after != nil {
		params.SetAfter(*after)
	}

	conn := &model.LoanConnection{}
	if graphql.FieldRequested(ctx, "totalCount") {
		total, err := r.db.CountLoans(ctx, store.CountLoansParams{
			LoanFilter: params.LoanFilter,
			AsOf:       params.AsOf,
		})
		if err != nil {
			return nil, err
		}
		conn.TotalCount, err = graphql.UnmarshalInt32(total)
		if err != nil {
			return nil, err
		}
	}
	if !graphql.AnyFieldRequested(ctx, "edges", "pageInfo") {
		return conn, nil
	}
	rows, err := r.db.ListLoans(ctx, params)
	if err != nil {
		return nil, err
	}
	conn.Edges, conn.PageInfo, err = page.edges(ctx, rows)
	if err != nil {
		return nil, err
	}
	return conn, nil
}
