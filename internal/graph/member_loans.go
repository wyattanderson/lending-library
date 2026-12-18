package graph

import (
	"context"

	"github.com/wyattanderson/lending-library/internal/graph/batch"
	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/identity"
	"github.com/wyattanderson/lending-library/internal/loader"
	"github.com/wyattanderson/lending-library/internal/store"
)

func (p loanPage) activeByMember(
	ctx context.Context,
	ids []identity.MemberID,
) ([]store.Loan, error) {
	params := store.ActiveLoansByMemberIDsParams{Ids: ids, PageSize: p.limit}
	if p.hasAfter {
		params.SetAfter(p.after)
	}
	return p.db.ActiveLoansByMemberIDs(ctx, params)
}

func (p loanPage) historyByMember(
	ctx context.Context,
	ids []identity.MemberID,
) ([]store.Loan, error) {
	params := store.HistoryByMemberIDsParams{Ids: ids, PageSize: p.limit}
	if p.hasAfter {
		params.SetAfter(p.after)
	}
	return p.db.HistoryByMemberIDs(ctx, params)
}

func loanMember(row store.Loan) identity.MemberID { return row.MemberID }

var (
	activeLoansByMember = loader.NewGrouped(loanPage.activeByMember, loanMember)
	historyByMember     = loader.NewGrouped(loanPage.historyByMember, loanMember)
	loanCountByMember   = loader.NewIndexed(
		(*store.Queries).LoanCountsByMemberIDs,
		func(row store.LoanCountsByMemberIDsRow) (identity.MemberID, int64) {
			return row.MemberID, row.Total
		},
	)
)

var (
	activeLoanPages    = batch.Connection(activeLoansByMember, memberKey, loanPage.edges)
	memberHistoryPages = batch.Connection(historyByMember, memberKey, loanPage.edges)
	memberLoanCount    = batch.Value(loanCountByMember, memberKey)
)

func (r memberResolver) ActiveLoans(
	ctx context.Context, member *model.Member, first int32, after *store.ListLoansCursor,
) (*model.LoanConnection, error) {
	return loanConnection(ctx, r.db, member, first, after, activeLoanPages, activeLoanCount)
}

func (r memberResolver) LoanHistory(
	ctx context.Context, member *model.Member, first int32, after *store.ListLoansCursor,
) (*model.LoanConnection, error) {
	return loanConnection(ctx, r.db, member, first, after, memberHistoryPages, memberLoanCount)
}
