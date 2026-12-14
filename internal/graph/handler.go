// Package graph serves the Lending Library GraphQL schema.
package graph

import (
	"context"
	"net/http"
	"strings"

	"github.com/99designs/gqlgen/graphql"
	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/extension"
	"github.com/99designs/gqlgen/graphql/handler/transport"
	"go.opentelemetry.io/otel/codes"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/trace"
)

// NewHandler builds the GraphQL HTTP endpoint.
func NewHandler(tp trace.TracerProvider, queries PersistedQueries) http.Handler {
	tracer := tp.Tracer("github.com/wyattanderson/lending-library/internal/graph")
	server := handler.New(NewExecutableSchema(Config{}))
	server.AddTransport(transport.Options{})
	server.AddTransport(transport.GET{})
	// Check for incremental delivery with @defer before the general JSON POST transport.
	server.AddTransport(transport.MultipartMixed{})
	server.AddTransport(transport.POST{})
	server.Use(queries)
	if !queries.Production {
		server.Use(extension.Introspection{})
	}
	server.AroundOperations(
		func(ctx context.Context, next graphql.OperationHandler) graphql.ResponseHandler {
			op := graphql.GetOperationContext(ctx)
			span := trace.SpanFromContext(ctx)
			kind := string(op.Operation.Operation)
			span.SetAttributes(semconv.GraphQLOperationTypeKey.String(kind))
			if op.Operation.Name != "" {
				span.SetAttributes(semconv.GraphQLOperationName(op.Operation.Name))
				span.SetName(kind + " " + op.Operation.Name)
			} else {
				span.SetName(kind)
			}
			return next(ctx)
		},
	)
	server.AroundRootFields(func(ctx context.Context, next graphql.RootResolver) graphql.Marshaler {
		root := graphql.GetFieldContext(ctx).Object
		field := graphql.GetRootFieldContext(ctx).Field.Name
		ctx, span := tracer.Start(ctx, root+"."+field)
		defer span.End()
		// Only introspection is available until resolvers are wired in.
		if !strings.HasPrefix(field, "__") {
			graphql.AddErrorf(ctx, "%s.%s is not implemented", root, field)
			return graphql.Null
		}
		return next(ctx)
	})
	server.AroundResponses(
		func(ctx context.Context, next graphql.ResponseHandler) *graphql.Response {
			resp := next(ctx)
			if resp != nil && len(resp.Errors) > 0 {
				trace.SpanFromContext(ctx).SetStatus(codes.Error, "GraphQL errors")
			}
			return resp
		},
	)
	// Operation middleware returns before gqlgen executes the response handler.
	// Keep the span open through the last incremental response.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, span := tracer.Start(r.Context(), "graphql")
		defer span.End()
		server.ServeHTTP(w, r.WithContext(ctx))
	})
}
