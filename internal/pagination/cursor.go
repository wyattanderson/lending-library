// Package pagination encodes keyset cursors for ordered queries.
package pagination

import (
	"encoding/base64"
	"strings"
	"unicode/utf8"
)

// Cursor stores the full sort key, so paging can resume without rereading
// the boundary row. The ID comes first and must not contain a colon.
func Cursor(id, key string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(id + ":" + key))
}

// Decode checks the ID with the connection's parser. A nil ID means the
// cursor is malformed or belongs to a different kind of record.
func Decode[ID any](cursor string, parseID func(string) *ID) (string, *ID) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil || !utf8.Valid(raw) {
		return "", nil
	}
	id, key, ok := strings.Cut(string(raw), ":")
	if !ok {
		return "", nil
	}
	return key, parseID(id)
}
