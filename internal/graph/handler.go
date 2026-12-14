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
	"github.com/vektah/gqlparser/v2/ast"
	"go.opentelemetry.io/otel/codes"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/trace"

	"github.com/wyattanderson/lending-library/internal/store"
)

// NewHandler builds the GraphQL HTTP endpoint.
func NewHandler(s *store.Store, tp trace.TracerProvider, queries PersistedQueries) http.Handler {
	tracer := tp.Tracer("github.com/wyattanderson/lending-library/internal/graph")
	server := handler.New(NewExecutableSchema(Config{Resolvers: &Resolver{store: s}}))
	server.AddTransport(transport.Options{})
	server.AddTransport(transport.GET{})
	// Check for incremental delivery with @defer before the general JSON POST transport.
	server.AddTransport(transport.MultipartMixed{})
	server.AddTransport(transport.SSE{})
	server.AddTransport(transport.POST{})
	server.Use(queries)
	if !queries.Production {
		server.Use(extension.Introspection{})
	}
	// Query siblings share a cache. Each subscription event and each serial
	// mutation field must see changes made since the previous result.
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
			switch op.Operation.Operation {
			case ast.Query:
				return next(withLoaders(ctx, s))
			case ast.Subscription:
				if !strings.Contains(op.Headers.Get("Accept"), "text/event-stream") {
					span.SetStatus(codes.Error, "subscriptions require an event stream")
					return graphql.OneShot(
						graphql.ErrorResponse(ctx, "subscriptions require an event stream"),
					)
				}
				responses := next(ctx)
				return func(ctx context.Context) *graphql.Response {
					return responses(withLoaders(ctx, s))
				}
			default:
				return next(ctx)
			}
		},
	)
	server.AroundRootFields(func(ctx context.Context, next graphql.RootResolver) graphql.Marshaler {
		root := graphql.GetFieldContext(ctx).Object
		field := graphql.GetRootFieldContext(ctx).Field.Name
		ctx, span := tracer.Start(ctx, root+"."+field)
		defer span.End()
		if graphql.GetOperationContext(ctx).Operation.Operation == ast.Mutation {
			ctx = withLoaders(ctx, s)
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
	// Keep the span open through the last incremental or streamed response.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, span := tracer.Start(r.Context(), "graphql")
		defer span.End()
		server.ServeHTTP(w, r.WithContext(ctx))
	})
}
