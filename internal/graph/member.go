package graph

import (
	"context"
	"errors"
	"strings"

	"github.com/99designs/gqlgen/graphql"

	"github.com/wyattanderson/lending-library/internal/framework/batch"
	"github.com/wyattanderson/lending-library/internal/framework/identity"
	"github.com/wyattanderson/lending-library/internal/framework/loader"
	"github.com/wyattanderson/lending-library/internal/framework/relay"
	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/lending"
	"github.com/wyattanderson/lending-library/internal/store"
)

type memberResolver struct{ *resolverRoot }

func (r *resolverRoot) Member() MemberResolver { return memberResolver{r} }

func memberFromRow(row store.Member) *model.Member {
	return &model.Member{
		Record: relay.NewRecord(row.ID),
		Name:   row.Name,
		Status: model.MemberStatus(row.Status),
	}
}

var memberByID = loader.NewIndexed(
	(*store.Queries).MembersByIDs,
	func(row store.Member) (lending.MemberID, *model.Member) {
		return row.ID, memberFromRow(row)
	},
)

func (r queryResolver) Member(ctx context.Context, id identity.NodeID) (*model.Member, error) {
	member, err := relay.LoadByNodeID(ctx, id, memberByID(ctx, r.db).Load)
	if errors.Is(err, loader.ErrNotFound) {
		return nil, nil
	}
	return member, err
}

func (queryResolver) LoanLimit(context.Context) (int32, error) {
	return lending.LoanLimit, nil
}

var activeLoanCountByMember = loader.NewIndexed(
	(*store.Queries).ActiveLoanCountsByMemberIDs,
	func(row store.ActiveLoanCountsByMemberIDsRow) (lending.MemberID, int64) {
		return row.MemberID, row.ActiveLoanCount
	},
)

func memberKey(m *model.Member) lending.MemberID { return m.DBID }

var activeLoanCount = batch.Value(activeLoanCountByMember, memberKey)

func (r memberResolver) ActiveLoanCount(ctx context.Context, member *model.Member) (int32, error) {
	count, err := activeLoanCount.Load(ctx, r.db, member)
	if err != nil {
		return 0, err
	}
	return graphql.UnmarshalInt32(count)
}

func (r queryResolver) Members(
	ctx context.Context,
	search *string,
	first int32,
	after *store.ListMembersCursor,
) (*model.MemberConnection, error) {
	limit, err := relay.PageLimit(first)
	if err != nil {
		return nil, err
	}
	params := store.ListMembersParams{PageSize: limit}
	if search != nil {
		params.Search = strings.TrimSpace(*search)
		params.MemberID = parseMemberID(params.Search)
	}
	if after != nil {
		params.SetAfter(*after)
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
	build := func(row store.Member) *model.Member {
		member := memberFromRow(row)
		byID.Prime(row.ID, member)
		return member
	}
	conn.Edges, conn.PageInfo, err = relay.ForwardEdges(
		rows,
		first,
		after,
		build,
		store.Member.ListMembersCursor,
	)
	if err != nil {
		return nil, err
	}
	return conn, nil
}

// A search term that isn't a member ID can still match a name.
func parseMemberID(text string) *lending.MemberID {
	var node identity.NodeID
	if err := node.UnmarshalGQL(text); err != nil {
		return nil
	}
	id, err := identity.As[lending.MemberKind](node)
	if err != nil {
		return nil
	}
	return &id
}
