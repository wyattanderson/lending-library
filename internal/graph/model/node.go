// Package model contains GraphQL models and their shared Relay behavior.
package model

import "github.com/wyattanderson/lending-library/internal/identity"

// RelayNode derives a global GraphQL ID from the node's typed local ID.
type RelayNode[K identity.Kind] struct {
	DBID identity.ID[K]
}

// ID resolves the GraphQL id field.
func (n RelayNode[K]) ID() identity.NodeID { return n.DBID.NodeID() }

// GetID implements Node.
func (n RelayNode[K]) GetID() identity.NodeID { return n.ID() }

// IsNode implements Node.
func (RelayNode[K]) IsNode() {}
