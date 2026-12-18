package model

// Edge pairs a node with its opaque position in a connection.
type Edge[N any] struct {
	Cursor string `json:"cursor"`
	Node   *N     `json:"node"`
}
