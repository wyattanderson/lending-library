package pagination_test

import (
	"encoding/base64"
	"math"
	"testing"

	"github.com/fxamacker/cbor/v2"
	"github.com/stretchr/testify/require"

	"github.com/wyattanderson/lending-library/internal/identity"
	"github.com/wyattanderson/lending-library/internal/pagination"
)

func TestCursorRoundTrip(t *testing.T) {
	for _, key := range []string{"", "Renée: Smith: Jr.", "1725460000000000"} {
		want := pagination.NewCursor(identity.MemberID{0: 1, 15: 42}, key)
		text, err := want.Encode()
		require.NoError(t, err)
		var got pagination.Cursor[identity.MemberKind, string]
		require.NoError(t, got.Decode(text))
		require.Equal(t, want, got)
	}
	for _, key := range []int64{math.MinInt64, 0, math.MaxInt64} {
		want := pagination.NewCursor(identity.LoanID{15: 42}, key)
		text, err := want.Encode()
		require.NoError(t, err)
		var got pagination.Cursor[identity.LoanKind, int64]
		require.NoError(t, got.Decode(text))
		require.Equal(t, want, got)
	}
}

func TestInvalidCursor(t *testing.T) {
	original := pagination.NewCursor(identity.MemberID{15: 42}, "Smith")
	other, err := pagination.NewCursor(identity.EquipmentID{15: 42}, "Smith").Encode()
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
		encode("mem", original.ID[:]),
		encode("mem", original.ID[:], nil),
		encode("mem", original.ID[:], "\xff"),
		encode("mem", original.ID[:15], "Smith"),
		encode("mem", make([]byte, 17), "Smith"),
	} {
		got := original
		require.Error(t, got.Decode(text))
		require.Equal(t, original, got)
	}
}
