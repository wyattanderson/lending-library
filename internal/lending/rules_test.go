package lending

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCheckoutBoundaries(t *testing.T) {
	const now = 1_000_000
	state := CheckoutState{ActiveCount: LoanLimit - 1}
	require.ErrorIs(t, state.Check(now, now), ErrInvalidDueDate)
	require.NoError(t, state.Check(now, now+1))

	state.ActiveCount++
	require.ErrorIs(t, state.Check(now, now+1), ErrLoanLimit)
	state.ActiveCount++
	require.ErrorIs(t, state.Check(now, now+1), ErrLoanLimit)
}
