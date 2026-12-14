package identity

import (
	"errors"
	"fmt"
	"io"
	"strconv"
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

// SingletonID reserves the zero ULID in a kind's namespace for its only node.
func SingletonID[K Kind]() NodeID {
	return ID[K]{}.NodeID()
}

func (id NodeID) String() string {
	return id.Prefix + "_" + id.ULID.String()
}

// MarshalGQL writes the prefixed ULID as a GraphQL ID.
func (id NodeID) MarshalGQL(w io.Writer) {
	_, _ = io.WriteString(w, strconv.Quote(id.String()))
}

// UnmarshalGQL accepts IDs in the namespaces served by this schema.
func (id *NodeID) UnmarshalGQL(v any) error {
	text, ok := v.(string)
	if !ok {
		return errors.New("expected a string node ID")
	}
	prefix, value, ok := strings.Cut(text, "_")
	if !ok {
		return errors.New("missing node ID prefix")
	}
	switch prefix {
	case (CategoryKind{}).Prefix(), (EquipmentKind{}).Prefix(), (MemberKind{}).Prefix(),
		(LoanKind{}).Prefix(), (LendingActivityKind{}).Prefix(), (WorkshopOverviewKind{}).Prefix():
	default:
		return errors.New("unknown node ID prefix")
	}
	raw, err := ulid.ParseStrict(value)
	if err != nil {
		return fmt.Errorf("invalid node ID: %w", err)
	}
	*id = NodeID{Prefix: prefix, ULID: raw}
	return nil
}
