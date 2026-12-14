package graph

import (
	"context"

	"github.com/wyattanderson/lending-library/internal/identity"
)

// LoadByNodeID checks the node's kind before calling the typed loader.
func LoadByNodeID[K identity.Kind, T any](
	ctx context.Context,
	id identity.NodeID,
	load func(context.Context, identity.ID[K]) (T, error),
) (T, error) {
	local, err := identity.As[K](id)
	if err != nil {
		var zero T
		return zero, err
	}
	return load(ctx, local)
}
