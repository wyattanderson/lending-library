package relay

import "github.com/wyattanderson/lending-library/internal/framework/identity"

// Record derives a global GraphQL ID from the node's typed local ID.
type Record[K identity.Kind] struct {
	DBID identity.ID[K]
}

// NewRecord infers the node kind from a typed row ID.
func NewRecord[K identity.Kind](id identity.ID[K]) Record[K] {
	return Record[K]{DBID: id}
}

// ID resolves the GraphQL id field.
func (n Record[K]) ID() identity.NodeID { return n.DBID.NodeID() }

// GetID implements Node.
func (n Record[K]) GetID() identity.NodeID { return n.ID() }

// IsNode implements Node.
func (Record[K]) IsNode() {}
