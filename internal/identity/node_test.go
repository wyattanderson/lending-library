package identity

import (
	"testing"

	"github.com/oklog/ulid/v2"
	"github.com/stretchr/testify/require"
)

func TestNodeIDRoundTrip(t *testing.T) {
	const text = "01ARZ3NDEKTSV4RRFFQ69G5FAV"
	raw := ulid.MustParse(text)
	for encoded, id := range map[string]NodeID{
		"cat_" + text:                    CategoryID(raw).NodeID(),
		"eqp_" + text:                    EquipmentID(raw).NodeID(),
		"mem_" + text:                    MemberID(raw).NodeID(),
		"lon_" + text:                    LoanID(raw).NodeID(),
		"act_" + text:                    LendingActivityID(raw).NodeID(),
		"ovw_00000000000000000000000000": SingletonID[WorkshopOverviewKind](),
	} {
		require.Equal(t, encoded, id.String())
		var decoded NodeID
		require.NoError(t, decoded.UnmarshalGQL(encoded))
		require.Equal(t, id, decoded)
	}
}

type testKind struct{}

func (testKind) Prefix() string { return "test" }

func TestAsWithoutPrefixRegistration(t *testing.T) {
	const text = "01ARZ3NDEKTSV4RRFFQ69G5FAV"
	var node NodeID
	require.NoError(t, node.UnmarshalGQL("test_"+text))

	id, err := As[testKind](node)
	require.NoError(t, err)
	require.Equal(t, ID[testKind](ulid.MustParse(text)), id)

	loan, err := As[LoanKind](node)
	require.EqualError(t, err, `expected "lon" ID, got "test"`)
	require.Zero(t, loan)
}

func TestInvalidNodeIDPreservesValue(t *testing.T) {
	original := LoanID(ulid.Make()).NodeID()
	for _, input := range []any{
		nil, 42, "", "01ARZ3NDEKTSV4RRFFQ69G5FAV", "_01ARZ3NDEKTSV4RRFFQ69G5FAV",
		"lon_short", "lon_01ARZ3NDEKTSV4RRFFQ69G5FA!",
	} {
		id := original
		require.Error(t, id.UnmarshalGQL(input), "input %v", input)
		require.Equal(t, original, id)
	}
}
