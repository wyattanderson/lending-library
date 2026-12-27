package graph_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/wyattanderson/lending-library/internal/framework/batch"
	"github.com/wyattanderson/lending-library/internal/framework/identity"
	"github.com/wyattanderson/lending-library/internal/framework/loader"
	"github.com/wyattanderson/lending-library/internal/graph"
	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/lending"
)

// Two returns for the same borrower. Each write reads the count first, and
// its response selects the new count twice through the normal resolver.
type returns struct {
	graph.ResolverRoot
	graph.MutationResolver
	graph.MemberResolver
	borrowers graph.LoanResolver
	count     *batch.Field[int, model.Member, int32]
	member    *model.Member
	active    int32
	before    []int32
}

func (r *returns) Mutation() graph.MutationResolver { return r }
func (r *returns) Member() graph.MemberResolver     { return r }
func (r *returns) Loan() graph.LoanResolver         { return r.borrowers }

func (r *returns) ReturnLoan(
	ctx context.Context,
	_ identity.NodeID,
	_ *model.EquipmentCondition,
) (model.ReturnLoanResult, error) {
	before, err := r.count.Load(ctx, 0, r.member)
	if err != nil {
		return nil, err
	}
	r.before = append(r.before, before)
	r.active--
	return &model.LoanChange{Loan: &model.Loan{MemberID: r.member.DBID}}, nil
}

func (r *returns) ActiveLoanCount(ctx context.Context, m *model.Member) (int32, error) {
	return r.count.Load(ctx, 0, m)
}

func TestMutationReadScopes(t *testing.T) {
	r := &returns{active: 2, member: &model.Member{}}
	members := loader.New(func(context.Context, int, []byte) (map[byte]*model.Member, error) {
		return map[byte]*model.Member{0: r.member}, nil
	})
	r.borrowers = borrowers{
		field: batch.By(members, func(l *model.Loan) byte { return l.MemberID[15] }),
	}
	var reads []int32
	counts := loader.New(
		func(context.Context, int, []lending.MemberID) (map[lending.MemberID]int32, error) {
			reads = append(reads, r.active)
			return map[lending.MemberID]int32{r.member.DBID: r.active}, nil
		},
	)
	r.count = batch.Value(counts, func(m *model.Member) lending.MemberID { return m.DBID })
	body := execute(t.Context(), t, r, `mutation {
		first: returnLoan(loanId:"lon_00000000000000000000000001") { ...After }
		second: returnLoan(loanId:"lon_00000000000000000000000002") { ...After }
	}
	fragment After on LoanChange {
		loan { borrower { activeLoanCount same: activeLoanCount } }
	}`)
	require.JSONEq(t, `{"data":{
		"first":{"loan":{"borrower":{"activeLoanCount":1,"same":1}}},
		"second":{"loan":{"borrower":{"activeLoanCount":0,"same":0}}}
	}}`, body)
	require.Equal(t, []int32{2, 1}, r.before)
	require.Equal(t, []int32{2, 1, 1, 0}, reads)
}
