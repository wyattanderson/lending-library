// Package graph serves the Lending Library GraphQL schema.
package graph

import (
	"net/http"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/extension"
	"github.com/99designs/gqlgen/graphql/handler/transport"
)

// NewHandler builds the GraphQL HTTP endpoint.
func NewHandler() http.Handler {
	server := handler.New(NewExecutableSchema(Config{Resolvers: &Resolver{}}))
	server.AddTransport(transport.Options{})
	server.AddTransport(transport.GET{})
	// Check for incremental delivery with @defer before the general JSON POST transport.
	server.AddTransport(transport.MultipartMixed{})
	server.AddTransport(transport.POST{})
	server.Use(extension.Introspection{})
	return server
}
