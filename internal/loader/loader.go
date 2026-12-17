// Package loader shares lazily created batch loaders within an operation.
package loader

import (
	"context"
	"sync"
	"time"

	"github.com/vikstrous/dataloadgen"
)

type scopeKey struct{}

type scope struct {
	mu        sync.Mutex
	instances map[instanceKey]any
}

type instanceKey struct {
	declaration any
	source      any
}

// WithScope starts a fresh loader cache shared by all descendants of ctx.
func WithScope(ctx context.Context) context.Context {
	return context.WithValue(ctx, scopeKey{}, &scope{instances: make(map[instanceKey]any)})
}

// Factory returns the loader for a data source in the current scope.
type Factory[S comparable, K comparable, V any] func(context.Context, S) *dataloadgen.Loader[K, V]

// NewIndexed adapts a batch query that returns at most one row per key.
// Pass the query as a method expression and project each row to its key and
// value. Rows can arrive in any order. Missing keys stay absent.
func NewIndexed[S comparable, K comparable, R, V any](
	query func(S, context.Context, []K) ([]R, error),
	entry func(R) (K, V),
) Factory[S, K, V] {
	return New(func(ctx context.Context, source S, keys []K) (map[K]V, error) {
		rows, err := query(source, ctx, keys)
		if err != nil {
			return nil, err
		}
		values := make(map[K]V, len(rows))
		for _, row := range rows {
			key, value := entry(row)
			values[key] = value
		}
		return values, nil
	})
}

// New declares a batch loader. Each declaration gets its own cache, even if
// two declarations use the same fetch function.
func New[S comparable, K comparable, V any](
	fetch func(context.Context, S, []K) (map[K]V, error),
) Factory[S, K, V] {
	return func(ctx context.Context, source S) *dataloadgen.Loader[K, V] {
		s := ctx.Value(scopeKey{}).(*scope)
		key := instanceKey{declaration: &fetch, source: source}
		s.mu.Lock()
		defer s.mu.Unlock()
		if cached, ok := s.instances[key]; ok {
			return cached.(*dataloadgen.Loader[K, V])
		}
		l := dataloadgen.NewMappedLoader(func(ctx context.Context, keys []K) (map[K]V, error) {
			return fetch(ctx, source, keys)
		}, dataloadgen.WithWait(time.Millisecond), dataloadgen.WithBatchCapacity(500))
		s.instances[key] = l
		return l
	}
}
