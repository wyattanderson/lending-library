package identity

import (
	"testing"

	"github.com/oklog/ulid/v2"
	"github.com/stretchr/testify/require"
)

func TestIDRoundTrip(t *testing.T) {
	const text = "01ARZ3NDEKTSV4RRFFQ69G5FAV"
	raw := ulid.MustParse(text)
	id := ID[testKind](raw)
	require.Equal(t, raw, id.ULID())
	require.Equal(t, text, id.String())

	value, err := id.Value()
	require.NoError(t, err)
	require.Equal(t, raw[:], value)

	var scanned ID[testKind]
	require.NoError(t, scanned.Scan(value))
	require.Equal(t, id, scanned)
}

func TestFailedScanPreservesID(t *testing.T) {
	original := ID[otherKind](ulid.Make())
	id := original
	require.ErrorIs(t, id.Scan(make([]byte, 15)), ulid.ErrDataSize)
	require.Equal(t, original, id)
}
