package graph

import (
	"context"

	"github.com/99designs/gqlgen/graphql"

	"github.com/wyattanderson/lending-library/internal/graph/batch"
	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/identity"
	"github.com/wyattanderson/lending-library/internal/loader"
	"github.com/wyattanderson/lending-library/internal/store"
)

// The loader source partitions batches by page. Compare cursors by value so
// the same arguments on different members share one per-parent LIMIT query.
type memberLoanPage struct {
	db       *store.Queries
	limit    int64
	hasAfter bool
	after    store.ListLoansCursor
}

func (p memberLoanPage) active(ctx context.Context, ids []identity.MemberID) ([]store.Loan, error) {
	params := store.ActiveLoansByMemberIDsParams{Ids: ids, PageSize: p.limit}
	if p.hasAfter {
		params.SetAfter(p.after)
	}
	return p.db.ActiveLoansByMemberIDs(ctx, params)
}

func (p memberLoanPage) history(
	ctx context.Context,
	ids []identity.MemberID,
) ([]store.Loan, error) {
	params := store.HistoryByMemberIDsParams{Ids: ids, PageSize: p.limit}
	if p.hasAfter {
		params.SetAfter(p.after)
	}
	return p.db.HistoryByMemberIDs(ctx, params)
}

func (p memberLoanPage) edges(
	ctx context.Context,
	rows []store.Loan,
) ([]*model.LoanEdge, *model.PageInfo, error) {
	var after *store.ListLoansCursor
	if p.hasAfter {
		after = &p.after
	}
	byID := loanByID(ctx, p.db)
	build := func(row store.Loan) *model.Loan {
		loan := loanFromRow(row)
		byID.Prime(row.ID, loan)
		return loan
	}
	return forwardEdges(rows, int32(p.limit-1), after, build, store.Loan.ListLoansCursor)
}

func loanMember(row store.Loan) identity.MemberID { return row.MemberID }

var (
	activeLoansByMember = loader.NewGrouped(memberLoanPage.active, loanMember)
	historyByMember     = loader.NewGrouped(memberLoanPage.history, loanMember)
	loanCountByMember   = loader.NewIndexed(
		(*store.Queries).LoanCountsByMemberIDs,
		func(row store.LoanCountsByMemberIDsRow) (identity.MemberID, int64) {
			return row.MemberID, row.Total
		},
	)
)

var (
	activeLoanPages = batch.Connection(activeLoansByMember, memberKey, memberLoanPage.edges)
	historyPages    = batch.Connection(historyByMember, memberKey, memberLoanPage.edges)
	loanCount       = batch.Value(loanCountByMember, memberKey)
)

func (r memberResolver) ActiveLoans(
	ctx context.Context, member *model.Member, first int32, after *store.ListLoansCursor,
) (*model.LoanConnection, error) {
	return r.loans(ctx, member, first, after, activeLoanPages, activeLoanCount)
}

func (r memberResolver) LoanHistory(
	ctx context.Context, member *model.Member, first int32, after *store.ListLoansCursor,
) (*model.LoanConnection, error) {
	return r.loans(ctx, member, first, after, historyPages, loanCount)
}

func (r memberResolver) loans(
	ctx context.Context, member *model.Member, first int32, after *store.ListLoansCursor,
	page *batch.Field[memberLoanPage, model.Member, batch.Page[model.Loan]],
	count *batch.Field[*store.Queries, model.Member, int64],
) (*model.LoanConnection, error) {
	limit, err := pageLimit(first)
	if err != nil {
		return nil, err
	}
	conn := &model.LoanConnection{}
	if graphql.FieldRequested(ctx, "totalCount") {
		total, err := count.Load(ctx, r.db, member)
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

	source := memberLoanPage{db: r.db, limit: limit, hasAfter: after != nil}
	if after != nil {
		source.after = *after
	}
	visible, err := page.Load(ctx, source, member)
	if err != nil {
		return nil, err
	}
	conn.Edges, conn.PageInfo = visible.Edges, visible.PageInfo
	return conn, nil
}
