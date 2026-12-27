package pagination_test

import (
	"encoding/base64"
	"math"
	"testing"

	"github.com/fxamacker/cbor/v2"
	"github.com/stretchr/testify/require"

	"github.com/wyattanderson/lending-library/internal/framework/identity"
	"github.com/wyattanderson/lending-library/internal/framework/pagination"
)

type itemKind struct{}

func (itemKind) Prefix() string { return "item" }

type otherKind struct{}

func (otherKind) Prefix() string { return "other" }

func TestCursorRoundTrip(t *testing.T) {
	for _, key := range []string{"", "Renée: Smith: Jr.", "1725460000000000"} {
		want := pagination.NewCursor(identity.ID[itemKind]{0: 1, 15: 42}, key)
		text, err := want.Encode()
		require.NoError(t, err)
		var got pagination.Cursor[itemKind, string]
		require.NoError(t, got.Decode(text))
		require.Equal(t, want, got)
	}
	for _, key := range []int64{math.MinInt64, 0, math.MaxInt64} {
		want := pagination.NewCursor(identity.ID[otherKind]{15: 42}, key)
		text, err := want.Encode()
		require.NoError(t, err)
		var got pagination.Cursor[otherKind, int64]
		require.NoError(t, got.Decode(text))
		require.Equal(t, want, got)
	}
}

func TestInvalidCursor(t *testing.T) {
	original := pagination.NewCursor(identity.ID[itemKind]{15: 42}, "Smith")
	other, err := pagination.NewCursor(identity.ID[otherKind]{15: 42}, "Smith").Encode()
	require.NoError(t, err)
	wrongKey, err := pagination.NewCursor(original.ID, int64(1)).Encode()
	require.NoError(t, err)
	encode := func(parts ...any) string {
		raw, err := cbor.Marshal(parts)
		require.NoError(t, err)
		return base64.RawURLEncoding.EncodeToString(raw)
	}
	for _, text := range []string{
		"!!!", "", other, wrongKey,
		encode("item", original.ID[:]),
		encode("item", original.ID[:], nil),
		encode("item", original.ID[:], "\xff"),
		encode("item", original.ID[:15], "Smith"),
		encode("item", make([]byte, 17), "Smith"),
	} {
		got := original
		require.Error(t, got.Decode(text))
		require.Equal(t, original, got)
	}
}
