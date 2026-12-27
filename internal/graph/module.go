// Package graph implements the Lending Library GraphQL schema.
package graph

import (
	"github.com/99designs/gqlgen/graphql"
	"go.uber.org/fx"

	"github.com/wyattanderson/lending-library/internal/framework/relay"
)

func newSchema(root ResolverRoot) graphql.ExecutableSchema {
	return NewExecutableSchema(Config{Resolvers: root})
}

// Module wires the GraphQL resolvers and their Relay refetch paths.
var Module = fx.Module("graph",
	relay.Module,
	fx.Provide(newResolvers, newSchema),
	relay.ProvideNode(activityByID),
	relay.ProvideNode(categoryByID),
	relay.ProvideNode(equipmentByID),
	relay.ProvideNode(loanByID),
	relay.ProvideNode(memberByID),
	relay.ProvideNode(overviewByID),
)
