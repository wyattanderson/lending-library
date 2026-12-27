package graph

import (
	"context"

	"github.com/99designs/gqlgen/graphql"

	"github.com/wyattanderson/lending-library/internal/framework/batch"
	"github.com/wyattanderson/lending-library/internal/framework/relay"
	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/store"
)

// The loader source partitions batches by page. Compare cursors by value so
// the same arguments on different parents share one per-parent LIMIT query.
type loanPage struct {
	db       *store.Queries
	limit    int64
	hasAfter bool
	after    store.ListLoansCursor
}

func newLoanPage(db *store.Queries, first int32, after *store.ListLoansCursor) (loanPage, error) {
	limit, err := relay.PageLimit(first)
	if err != nil {
		return loanPage{}, err
	}
	page := loanPage{db: db, limit: limit, hasAfter: after != nil}
	if after != nil {
		page.after = *after
	}
	return page, nil
}

func (p loanPage) edges(
	ctx context.Context,
	rows []store.Loan,
) ([]*model.LoanEdge, *relay.PageInfo, error) {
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
	return relay.ForwardEdges(rows, int32(p.limit-1), after, build, store.Loan.ListLoansCursor)
}

func loanConnection[P any](
	ctx context.Context, db *store.Queries, parent *P, first int32, after *store.ListLoansCursor,
	page *batch.Field[loanPage, P, batch.Page[model.Loan]],
	count *batch.Field[*store.Queries, P, int64],
) (*model.LoanConnection, error) {
	source, err := newLoanPage(db, first, after)
	if err != nil {
		return nil, err
	}
	conn := &model.LoanConnection{}
	if graphql.FieldRequested(ctx, "totalCount") {
		total, err := count.Load(ctx, db, parent)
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

	visible, err := page.Load(ctx, source, parent)
	if err != nil {
		return nil, err
	}
	conn.Edges, conn.PageInfo = visible.Edges, visible.PageInfo
	return conn, nil
}
