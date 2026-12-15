package graph

import (
	"context"

	"go.uber.org/fx"

	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/identity"
	"github.com/wyattanderson/lending-library/internal/loader"
	"github.com/wyattanderson/lending-library/internal/store"
)

type nodeLookup struct {
	prefix string
	load   func(context.Context, *store.Queries, identity.NodeID) (model.Node, error)
}

func provideNode[K identity.Kind, T model.Node](
	byID loader.Factory[*store.Queries, identity.ID[K], T],
) fx.Option {
	var kind K
	lookup := nodeLookup{
		prefix: kind.Prefix(),
		load: func(ctx context.Context, db *store.Queries, id identity.NodeID) (model.Node, error) {
			return LoadByNodeID(ctx, id, byID(ctx, db).Load)
		},
	}
	return fx.Supply(fx.Annotated{Group: "nodes", Target: lookup})
}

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
