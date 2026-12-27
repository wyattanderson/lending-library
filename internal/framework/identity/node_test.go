package identity

import (
	"testing"

	"github.com/oklog/ulid/v2"
	"github.com/stretchr/testify/require"
)

type testKind struct{}

func (testKind) Prefix() string { return "test" }

type otherKind struct{}

func (otherKind) Prefix() string { return "other" }

func TestAsWithoutPrefixRegistration(t *testing.T) {
	const text = "01ARZ3NDEKTSV4RRFFQ69G5FAV"
	var node NodeID
	require.NoError(t, node.UnmarshalGQL("test_"+text))

	id, err := As[testKind](node)
	require.NoError(t, err)
	require.Equal(t, ID[testKind](ulid.MustParse(text)), id)

	other, err := As[otherKind](node)
	require.EqualError(t, err, `expected "other" ID, got "test"`)
	require.Zero(t, other)
}

func TestInvalidNodeIDPreservesValue(t *testing.T) {
	original := ID[testKind](ulid.Make()).NodeID()
	for _, input := range []any{
		nil, 42, "", "01ARZ3NDEKTSV4RRFFQ69G5FAV", "_01ARZ3NDEKTSV4RRFFQ69G5FAV",
		"test_short", "test_01ARZ3NDEKTSV4RRFFQ69G5FA!",
	} {
		id := original
		require.Error(t, id.UnmarshalGQL(input), "input %v", input)
		require.Equal(t, original, id)
	}
}
