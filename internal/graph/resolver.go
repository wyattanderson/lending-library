package graph

import (
	"context"
	"errors"
	"fmt"

	"go.uber.org/fx"

	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/identity"
	"github.com/wyattanderson/lending-library/internal/loader"
	"github.com/wyattanderson/lending-library/internal/store"
)

type resolverRoot struct {
	db    *store.Queries
	loans *store.LoanWriter
	nodes map[string]nodeLookup
}

func (r *resolverRoot) Query() QueryResolver { return queryResolver{r} }

type queryResolver struct{ *resolverRoot }

func (r *resolverRoot) Mutation() MutationResolver { return mutationResolver{r} }

type mutationResolver struct{ *resolverRoot }

type resolverParams struct {
	fx.In
	DB    *store.Queries
	Loans *store.LoanWriter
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
	return &resolverRoot{db: p.DB, loans: p.Loans, nodes: nodes}, nil
}

func (r queryResolver) Node(ctx context.Context, id identity.NodeID) (model.Node, error) {
	n, ok := r.nodes[id.Prefix]
	if !ok {
		return nil, nil
	}
	node, err := n.load(ctx, r.db, id)
	if errors.Is(err, loader.ErrNotFound) {
		return nil, nil
	}
	return node, err
}
