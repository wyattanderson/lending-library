// Package relay provides typed Relay nodes and forward connections.
package relay

// Edge pairs a node with its opaque position in a connection.
type Edge[N any] struct {
	Cursor string `json:"cursor"`
	Node   *N     `json:"node"`
}

// PageInfo describes the visible edges and whether more results are available.
type PageInfo struct {
	HasNextPage     bool    `json:"hasNextPage"`
	HasPreviousPage bool    `json:"hasPreviousPage"`
	StartCursor     *string `json:"startCursor,omitempty"`
	EndCursor       *string `json:"endCursor,omitempty"`
}
