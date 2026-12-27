// Package batch resolves a gqlgen field for the visible parents in its
// selection. gqlgen still decides whether and when to invoke that field.
package batch

import (
	"context"
	"slices"

	"github.com/wyattanderson/lending-library/internal/framework/loader"
	"github.com/wyattanderson/lending-library/internal/framework/relay"
)

type result[V any] struct {
	value    V
	err      error
	anchor   any
	children any
}

// Field describes one lookup on a parent. Declare it once alongside the
// loader. Fields share cached rows but never each other's projections.
type Field[S comparable, P, V any] struct {
	checks []func(context.Context, *P) (bool, error)
	fetch  func(context.Context, S, []*P, map[*P]result[V])
}

// When derives a field that checks each parent before extracting any keys.
// False leaves the value absent. An error belongs to that parent's field.
// Checks run in order even when another field has already loaded the row.
func (f *Field[S, P, V]) When(check func(context.Context, *P) (bool, error)) *Field[S, P, V] {
	return &Field[S, P, V]{checks: append(slices.Clip(f.checks), check), fetch: f.fetch}
}

func (f *Field[S, P, V]) resolve(
	ctx, operation context.Context,
	source S,
	parents []*P,
) map[*P]result[V] {
	out := make(map[*P]result[V], len(parents))
	if len(f.checks) > 0 {
		eligible := make([]*P, 0, len(parents))
	nextParent:
		for _, parent := range parents {
			for _, check := range f.checks {
				if ok, err := check(operation, parent); err != nil || !ok {
					out[parent] = result[V]{err: err}
					continue nextParent
				}
			}
			eligible = append(eligible, parent)
		}
		parents = eligible
	}
	if len(parents) > 0 {
		f.fetch(ctx, source, parents, out)
	}
	return out
}

// Each group gets a fresh projector so that only its successful, visible
// children become siblings. Duplicate keys are projected just once.
func declare[S comparable, P any, K comparable, V, R any](
	factory loader.Factory[S, K, V], key func(*P) K,
	project func(context.Context, S) func(V) result[R],
) *Field[S, P, R] {
	return &Field[S, P, R]{
		fetch: func(ctx context.Context, source S, parents []*P, out map[*P]result[R]) {
			keys := make([]K, len(parents))
			for i, parent := range parents {
				keys[i] = key(parent)
			}
			rows := factory(ctx, source).LoadMany(ctx, keys)
			build := project(ctx, source)
			computed := make(map[K]result[R], len(rows))
			for i, k := range keys {
				value, ok := computed[k]
				if !ok {
					row := rows[k]
					if row.Err != nil {
						value.err = row.Err
					} else {
						value = build(row.Value)
					}
					computed[k] = value
				}
				out[parents[i]] = value
			}
		},
	}
}

// Value declares a lookup used directly or as input to a computation.
func Value[S comparable, P any, K comparable, V any](
	factory loader.Factory[S, K, V], key func(*P) K,
) *Field[S, P, V] {
	return declare(factory, key, func(context.Context, S) func(V) result[V] {
		return func(v V) result[V] { return result[V]{value: v} }
	})
}

// By declares an object relationship and groups its results for child fields.
func By[S comparable, P any, K comparable, N any](
	factory loader.Factory[S, K, *N], key func(*P) K,
) *Field[S, P, *N] {
	return declare(factory, key, func(context.Context, S) func(*N) result[*N] {
		children := &group[N]{}
		return func(node *N) result[*N] {
			if node == nil {
				return result[*N]{}
			}
			children.parents = append(children.parents, node)
			return result[*N]{value: node, anchor: node, children: children}
		}
	})
}

// Page contains just the visible part of one parent's connection.
type Page[N any] struct {
	Edges    []*relay.Edge[N]
	PageInfo *relay.PageInfo
}

// Connection builds each page independently and groups the visible nodes
// across all pages, excluding every lookahead row.
func Connection[S comparable, P any, K comparable, R, N any](
	factory loader.Factory[S, K, []R], key func(*P) K,
	build func(S, context.Context, []R) ([]*relay.Edge[N], *relay.PageInfo, error),
) *Field[S, P, Page[N]] {
	return declare(factory, key, func(ctx context.Context, source S) func([]R) result[Page[N]] {
		children := &group[N]{}
		return func(rows []R) result[Page[N]] {
			edges, info, err := build(source, ctx, rows)
			value := result[Page[N]]{value: Page[N]{edges, info}, err: err}
			if err == nil && len(edges) > 0 {
				for _, edge := range edges {
					children.parents = append(children.parents, edge.Node)
				}
				value.anchor, value.children = edges[0], children
			}
			return value
		}
	})
}
