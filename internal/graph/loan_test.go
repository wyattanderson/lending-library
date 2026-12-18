package graph

import (
	"testing"
	"time"

	"github.com/99designs/gqlgen/graphql"
	"github.com/stretchr/testify/require"

	"github.com/wyattanderson/lending-library/internal/graph/model"
)

func TestLoanOverdueCutoff(t *testing.T) {
	// SQLite stores whole microseconds. A due time equal to the directory's
	// cutoff must stay current even if the operation started a fraction later.
	due := time.UnixMicro(123)
	loan := &model.Loan{DueAt: due}
	var resolver loanResolver
	for _, test := range []struct {
		elapsed time.Duration
		overdue bool
	}{
		{0, false},
		{time.Microsecond - time.Nanosecond, false},
		{time.Microsecond, true},
	} {
		op := &graphql.OperationContext{}
		op.Stats.OperationStart = due.Add(test.elapsed)
		ctx := graphql.WithOperationContext(t.Context(), op)
		overdue, err := resolver.IsOverdue(ctx, loan)
		require.NoError(t, err)
		require.Equal(t, test.overdue, overdue, "elapsed %s", test.elapsed)
	}
}
