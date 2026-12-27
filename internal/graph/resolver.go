package graph

import (
	"context"

	"github.com/wyattanderson/lending-library/internal/framework/identity"
	"github.com/wyattanderson/lending-library/internal/framework/relay"
	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/store"
)

type resolverRoot struct {
	db    *store.Queries
	loans *store.LoanWriter
	nodes *relay.Registry
}

func (r *resolverRoot) Query() QueryResolver { return queryResolver{r} }

type queryResolver struct{ *resolverRoot }

func (r *resolverRoot) Mutation() MutationResolver { return mutationResolver{r} }

type mutationResolver struct{ *resolverRoot }

func newResolvers(db *store.Queries, loans *store.LoanWriter, nodes *relay.Registry) ResolverRoot {
	return &resolverRoot{db: db, loans: loans, nodes: nodes}
}

func (r queryResolver) Node(ctx context.Context, id identity.NodeID) (model.Node, error) {
	return r.nodes.Node(ctx, id)
}
