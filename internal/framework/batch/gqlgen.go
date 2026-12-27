package batch

import (
	"context"
	"errors"
	"sync"

	"github.com/99designs/gqlgen/graphql"
	"github.com/vektah/gqlparser/v2/ast"

	"github.com/wyattanderson/lending-library/internal/framework/loader"
	"github.com/wyattanderson/lending-library/internal/framework/relay"
)

type scopeKey struct{}

type scope struct {
	operation context.Context
	groups    sync.Map
}

// WithScope starts an operation with fresh row and relationship caches.
// Keep its context for policy checks so they never inherit a sibling's path.
func WithScope(ctx context.Context) context.Context {
	ctx = loader.WithScope(ctx)
	return context.WithValue(ctx, scopeKey{}, &scope{operation: ctx})
}

// AfterWrite discards both row and field results. A mutation that needs to
// read its own writes inside the resolver can call it at the commit point.
func AfterWrite(ctx context.Context) {
	loader.Reset(ctx)
	ctx.Value(scopeKey{}).(*scope).groups.Clear()
}

// MutationScopes gives each serial mutation its own scope, then clears
// pre-write reads before gqlgen resolves any fields of the returned payload.
func MutationScopes(ctx context.Context, next graphql.Resolver) (any, error) {
	if graphql.GetOperationContext(ctx).Operation.Operation != ast.Mutation ||
		graphql.GetFieldContext(ctx).Field.Field != graphql.GetRootFieldContext(ctx).Field.Field {
		return next(ctx)
	}
	ctx = WithScope(ctx)
	defer AfterWrite(ctx)
	return next(ctx)
}

type group[P any] struct {
	parents []*P
	fields  sync.Map
}

func once[T any](m *sync.Map, key any, run func() T) T {
	if f, ok := m.Load(key); ok {
		return f.(func() T)()
	}
	f, _ := m.LoadOrStore(key, sync.OnceValue(run))
	return f.(func() T)()
}

// A resolver may consult several relationships and return just one. Match
// the actual returned object (or the first edge of its page) to its group.
type childKey struct {
	field  *graphql.FieldContext
	anchor any
}

// When several projections return the exact same pointer we cannot tell
// which group the resolver chose. Resolve that occurrence from its own
// object or page, keeping the shared row cache.
func (s *scope) publish(key childKey, children any) {
	if previous, loaded := s.groups.LoadOrStore(key, children); loaded && previous != children {
		s.groups.Store(key, struct{}{})
	}
}

func published[P any](s *scope, key childKey) *group[P] {
	value, _ := s.groups.Load(key)
	g, _ := value.(*group[P])
	return g
}

// A direct object resolver can publish its whole result group. Otherwise
// match only list -> index -> field or edges -> index -> node -> field,
// never an arbitrary ancestor of the same type.
func siblings[P any](s *scope, field *graphql.FieldContext, parent *P) *group[P] {
	node := field.Parent
	if g := published[P](s, childKey{node, parent}); g != nil {
		return g
	}
	if node == nil || node.Parent == nil {
		return &group[P]{parents: []*P{parent}}
	}
	type listKey struct{ list *graphql.FieldContext }
	if node.Index != nil {
		list := node.Parent
		if nodes, ok := list.Result.([]*P); ok && nodes[*node.Index] == parent {
			return once(&s.groups, listKey{list}, func() *group[P] {
				return &group[P]{parents: nodes}
			})
		}
	}
	if node.Parent.Index == nil {
		return &group[P]{parents: []*P{parent}}
	}
	list := node.Parent.Parent
	edges, ok := list.Result.([]*relay.Edge[P])
	if !ok || edges[*node.Parent.Index].Node != parent {
		return &group[P]{parents: []*P{parent}}
	}

	// A batched connection has already combined the visible edges of
	// every page. A root connection has just this one list.
	if g := published[P](s, childKey{list.Parent, edges[0]}); g != nil {
		return g
	}
	return once(&s.groups, listKey{list}, func() *group[P] {
		nodes := make([]*P, len(edges))
		for i, edge := range edges {
			nodes[i] = edge.Node
		}
		return &group[P]{parents: nodes}
	})
}

type fieldKey struct {
	selection   *ast.Field
	declaration any
	source      any
}

// Load evaluates the declaration once for the visible group and arguments.
// Decisions are indexed by parent, since two parents can share a foreign key
// without sharing permission to follow it.
func (f *Field[S, P, V]) Load(ctx context.Context, source S, parent *P) (V, error) {
	s := ctx.Value(scopeKey{}).(*scope)
	field := graphql.GetFieldContext(ctx)
	peers := siblings(s, field, parent)
	key := fieldKey{field.Field.Field, f, source}
	values := once(&peers.fields, key, func() map[*P]result[V] {
		return f.resolve(ctx, s.operation, source, peers.parents)
	})
	item, ok := values[parent]
	if !ok {
		return item.value, errors.New("batch: parent missing from field group")
	}
	if item.children != nil {
		s.publish(childKey{field, item.anchor}, item.children)
	}
	return item.value, item.err
}
