package graph

import (
	"context"
	"errors"
	"fmt"

	"github.com/vikstrous/dataloadgen"
	"go.uber.org/fx"

	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/identity"
	"github.com/wyattanderson/lending-library/internal/store"
)

type resolverRoot struct {
	ResolverRoot
	query QueryResolver
}

func (r resolverRoot) Query() QueryResolver { return r.query }

type queryResolver struct {
	db    *store.Queries
	nodes map[string]nodeLookup
}

type resolverParams struct {
	fx.In
	DB    *store.Queries
	Nodes []nodeLookup `group:"nodes"`
}

func newResolvers(p resolverParams) (ResolverRoot, error) {
	nodes := make(map[string]nodeLookup, len(p.Nodes))
	for _, n := range p.Nodes {
		if _, exists := nodes[n.prefix]; exists {
			return nil, fmt.Errorf("duplicate node loader for prefix %q", n.prefix)
		}
		nodes[n.prefix] = n
	}
	return resolverRoot{query: queryResolver{db: p.DB, nodes: nodes}}, nil
}

func (r queryResolver) Node(ctx context.Context, id identity.NodeID) (model.Node, error) {
	n, ok := r.nodes[id.Prefix]
	if !ok {
		return nil, nil
	}
	node, err := n.load(ctx, r.db, id)
	if errors.Is(err, dataloadgen.ErrNotFound) {
		return nil, nil
	}
	return node, err
}
