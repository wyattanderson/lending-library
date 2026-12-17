package graph

import (
	"context"
	"errors"
	"strings"

	"github.com/99designs/gqlgen/graphql"
	"github.com/vikstrous/dataloadgen"

	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/identity"
	"github.com/wyattanderson/lending-library/internal/lending"
	"github.com/wyattanderson/lending-library/internal/loader"
	"github.com/wyattanderson/lending-library/internal/pagination"
	"github.com/wyattanderson/lending-library/internal/store"
)

type memberResolver struct{ *resolverRoot }

func (r *resolverRoot) Member() MemberResolver { return memberResolver{r} }

func memberFromRow(row store.Member) *model.Member {
	return &model.Member{
		RelayNode: model.NewRelayNode(row.ID),
		Name:      row.Name,
		Status:    model.MemberStatus(row.Status),
	}
}

var memberByID = loader.NewIndexed(
	(*store.Queries).MembersByIDs,
	func(row store.Member) (identity.MemberID, *model.Member) {
		return row.ID, memberFromRow(row)
	},
)

func (r queryResolver) Member(ctx context.Context, id identity.NodeID) (*model.Member, error) {
	member, err := LoadByNodeID(ctx, id, memberByID(ctx, r.db).Load)
	if errors.Is(err, dataloadgen.ErrNotFound) {
		return nil, nil
	}
	return member, err
}

func (queryResolver) LoanLimit(context.Context) (int32, error) {
	return lending.LoanLimit, nil
}

var activeLoanCountByMember = loader.NewIndexed(
	(*store.Queries).ActiveLoanCountsByMemberIDs,
	func(row store.ActiveLoanCountsByMemberIDsRow) (identity.MemberID, int64) {
		return row.MemberID, row.ActiveLoanCount
	},
)

func (r memberResolver) ActiveLoanCount(ctx context.Context, member *model.Member) (int32, error) {
	count, err := activeLoanCountByMember(ctx, r.db).Load(ctx, member.DBID)
	if err != nil {
		return 0, err
	}
	return graphql.UnmarshalInt32(count)
}

func (r queryResolver) Members(
	ctx context.Context,
	search *string,
	first int32,
	after *string,
) (*model.MemberConnection, error) {
	limit, err := pageLimit(first)
	if err != nil {
		return nil, err
	}
	params := store.ListMembersParams{PageSize: limit}
	if search != nil {
		params.Search = strings.TrimSpace(*search)
		params.MemberID = parseMemberID(params.Search)
	}
	if after != nil {
		params.AfterName, params.AfterID = pagination.Decode(*after, parseMemberID)
		if params.AfterID == nil {
			return nil, errors.New("invalid member cursor")
		}
	}

	conn := &model.MemberConnection{}
	if graphql.FieldRequested(ctx, "totalCount") {
		total, err := r.db.CountMembers(ctx, store.CountMembersParams{
			Search:   params.Search,
			MemberID: params.MemberID,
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

	rows, err := r.db.ListMembers(ctx, params)
	if err != nil {
		return nil, err
	}
	byID := memberByID(ctx, r.db)
	makeEdge := func(row store.Member) (*model.MemberEdge, *string) {
		edge := &model.MemberEdge{
			Cursor: pagination.Cursor(row.ID.NodeID().String(), row.Name),
			Node:   memberFromRow(row),
		}
		byID.Prime(row.ID, edge.Node)
		return edge, &edge.Cursor
	}
	conn.Edges, conn.PageInfo = forwardEdges(rows, first, after, makeEdge)
	return conn, nil
}

// A search term that isn't a member ID can still match a name.
func parseMemberID(text string) *identity.MemberID {
	var node identity.NodeID
	if err := node.UnmarshalGQL(text); err != nil {
		return nil
	}
	id, err := identity.As[identity.MemberKind](node)
	if err != nil {
		return nil
	}
	return &id
}
