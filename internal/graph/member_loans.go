package graph

import (
	"context"

	"github.com/wyattanderson/lending-library/internal/framework/batch"
	"github.com/wyattanderson/lending-library/internal/framework/loader"
	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/lending"
	"github.com/wyattanderson/lending-library/internal/store"
)

func (p loanPage) activeByMember(
	ctx context.Context,
	ids []lending.MemberID,
) ([]store.Loan, error) {
	params := store.ActiveLoansByMemberIDsParams{Ids: ids, PageSize: p.limit}
	if p.hasAfter {
		params.SetAfter(p.after)
	}
	return p.db.ActiveLoansByMemberIDs(ctx, params)
}

func (p loanPage) historyByMember(
	ctx context.Context,
	ids []lending.MemberID,
) ([]store.Loan, error) {
	params := store.HistoryByMemberIDsParams{Ids: ids, PageSize: p.limit}
	if p.hasAfter {
		params.SetAfter(p.after)
	}
	return p.db.HistoryByMemberIDs(ctx, params)
}

func loanMember(row store.Loan) lending.MemberID { return row.MemberID }

var (
	activeLoansByMember = loader.NewGrouped(loanPage.activeByMember, loanMember)
	historyByMember     = loader.NewGrouped(loanPage.historyByMember, loanMember)
	loanCountByMember   = loader.NewIndexed(
		(*store.Queries).LoanCountsByMemberIDs,
		func(row store.LoanCountsByMemberIDsRow) (lending.MemberID, int64) {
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
