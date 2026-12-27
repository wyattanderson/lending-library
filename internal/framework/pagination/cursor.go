// Package pagination encodes keyset cursors for ordered queries.
package pagination

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"reflect"
	"strconv"
	"strings"

	"github.com/fxamacker/cbor/v2"

	"github.com/wyattanderson/lending-library/internal/framework/identity"
)

// Cursor retains the full sort key so a page can resume even if the boundary
// row has left the results. ID breaks ties between equal keys.
type Cursor[K identity.Kind, Key any] struct {
	ID  identity.ID[K]
	Key Key
}

// NewCursor infers the kind and sort key type from a query row.
func NewCursor[K identity.Kind, Key any](id identity.ID[K], key Key) Cursor[K, Key] {
	return Cursor[K, Key]{ID: id, Key: key}
}

// Use a CBOR tuple with a binary ULID. Decode into a slice to check its exact
// length and a pointer to distinguish null from a valid zero sort key.
type tuple[Key any] struct {
	_      struct{} `cbor:",toarray"`
	Prefix string
	ID     []byte
	Key    *Key
}

// Encode returns an opaque, URL-safe GraphQL cursor.
func (c Cursor[K, Key]) Encode() (string, error) {
	node := c.ID.NodeID()
	raw, err := cbor.Marshal(tuple[Key]{Prefix: node.Prefix, ID: node.ULID[:], Key: &c.Key})
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// Decode validates the node kind and sort key before replacing the cursor.
func (c *Cursor[K, Key]) Decode(text string) error {
	raw, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil {
		return err
	}
	var t tuple[Key]
	if err := cbor.Unmarshal(raw, &t); err != nil {
		return err
	}
	var kind K
	if t.Prefix != kind.Prefix() || len(t.ID) != len(c.ID) || t.Key == nil {
		return errors.New("invalid cursor")
	}
	*c = NewCursor(identity.ID[K](t.ID), *t.Key)
	return nil
}

// MarshalGQLContext writes the opaque cursor as a GraphQL string.
func (c Cursor[K, Key]) MarshalGQLContext(_ context.Context, w io.Writer) error {
	text, err := c.Encode()
	if err != nil {
		return err
	}
	_, err = io.WriteString(w, strconv.Quote(text))
	return err
}

// UnmarshalGQLContext checks the cursor before invoking a connection resolver.
func (c *Cursor[K, Key]) UnmarshalGQLContext(_ context.Context, value any) error {
	text, ok := value.(string)
	if !ok || c.Decode(text) != nil {
		kind := strings.TrimSuffix(reflect.TypeFor[K]().Name(), "Kind")
		return errors.New("invalid " + strings.ToLower(kind) + " cursor")
	}
	return nil
}
