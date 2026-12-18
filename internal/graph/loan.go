package graph

import (
	"context"
	"time"

	"github.com/99designs/gqlgen/graphql"

	"github.com/wyattanderson/lending-library/internal/graph/batch"
	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/identity"
	"github.com/wyattanderson/lending-library/internal/loader"
	"github.com/wyattanderson/lending-library/internal/store"
)

type loanResolver struct{ *resolverRoot }

func (r *resolverRoot) Loan() LoanResolver { return loanResolver{r} }

func loanFromRow(row store.Loan) *model.Loan {
	loan := &model.Loan{
		RelayNode:    model.NewRelayNode(row.ID),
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
	func(row store.Loan) (identity.LoanID, *model.Loan) {
		return row.ID, loanFromRow(row)
	},
)

var borrower = batch.By(memberByID, func(l *model.Loan) identity.MemberID {
	return l.MemberID
})

var loanEquipment = batch.By(equipmentByID, func(l *model.Loan) identity.EquipmentID {
	return l.EquipmentID
})

func (r loanResolver) Borrower(ctx context.Context, loan *model.Loan) (*model.Member, error) {
	return borrower.Load(ctx, r.db, loan)
}

func (r loanResolver) Equipment(ctx context.Context, loan *model.Loan) (*model.Equipment, error) {
	return loanEquipment.Load(ctx, r.db, loan)
}

func (loanResolver) IsOverdue(ctx context.Context, loan *model.Loan) (bool, error) {
	// Both deferred sections must agree even if the due time passes between them.
	asOf := graphql.GetOperationContext(ctx).Stats.OperationStart
	return loan.ReturnedAt == nil && loan.DueAt.Before(asOf), nil
}
