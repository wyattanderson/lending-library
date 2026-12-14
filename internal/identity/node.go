package identity

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/oklog/ulid/v2"
)

// NodeID is the globally scoped GraphQL representation of a typed ID.
type NodeID struct {
	Prefix string
	ULID   ulid.ULID
}

// NodeID adds the kind's prefix for Relay.
func (id ID[K]) NodeID() NodeID {
	var kind K
	return NodeID{Prefix: kind.Prefix(), ULID: id.ULID()}
}

// As converts a global node ID to a local ID after checking its kind.
func As[K Kind](id NodeID) (ID[K], error) {
	var kind K
	if expected := kind.Prefix(); id.Prefix != expected {
		return ID[K]{}, fmt.Errorf("expected %q ID, got %q", expected, id.Prefix)
	}
	return ID[K](id.ULID), nil
}

// SingletonID reserves the zero ULID in a kind's namespace for its only node.
func SingletonID[K Kind]() NodeID {
	return ID[K]{}.NodeID()
}

func (id NodeID) String() string {
	return id.Prefix + "_" + id.ULID.String()
}

// MarshalGQL writes the prefixed ULID as a GraphQL ID.
func (id NodeID) MarshalGQL(w io.Writer) {
	encoded, _ := json.Marshal(id.String())
	_, _ = w.Write(encoded)
}

// UnmarshalGQL parses the wire format. As checks the prefix for a specific kind.
func (id *NodeID) UnmarshalGQL(v any) error {
	text, ok := v.(string)
	if !ok {
		return errors.New("expected a string node ID")
	}
	prefix, value, ok := strings.Cut(text, "_")
	if !ok || prefix == "" {
		return errors.New("missing node ID prefix")
	}
	raw, err := ulid.ParseStrict(value)
	if err != nil {
		return fmt.Errorf("invalid node ID: %w", err)
	}
	*id = NodeID{Prefix: prefix, ULID: raw}
	return nil
}
