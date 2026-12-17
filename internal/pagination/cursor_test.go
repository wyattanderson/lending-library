package pagination_test

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/wyattanderson/lending-library/internal/pagination"
)

func TestCursor(t *testing.T) {
	parse := func(id string) *string {
		local, ok := strings.CutPrefix(id, "item_")
		if !ok {
			return nil
		}
		return &local
	}
	for _, key := range []string{"", "Renée: Smith: Jr.", "1725460000000000"} {
		cursor := pagination.Cursor("item_42", key)
		require.Equal(t, base64.RawURLEncoding.EncodeToString([]byte("item_42:"+key)), cursor)
		got, id := pagination.Decode(cursor, parse)
		require.NotNil(t, id)
		require.Equal(t, "42", *id)
		require.Equal(t, key, got)
	}
	for _, cursor := range []string{
		"!!!",
		base64.RawURLEncoding.EncodeToString([]byte("item_42")),
		pagination.Cursor("other_42", "Smith"),
		pagination.Cursor("item_42", "\xff"),
	} {
		_, id := pagination.Decode(cursor, parse)
		require.Nil(t, id)
	}
}
