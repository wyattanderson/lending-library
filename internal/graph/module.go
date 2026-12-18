package graph

import "go.uber.org/fx"

// Module wires the GraphQL resolvers and their Relay refetch paths.
var Module = fx.Module("graph",
	fx.Provide(newResolvers),
	provideNode(activityByID),
	provideNode(categoryByID),
	provideNode(equipmentByID),
	provideNode(loanByID),
	provideNode(memberByID),
	provideNode(overviewByID),
)
