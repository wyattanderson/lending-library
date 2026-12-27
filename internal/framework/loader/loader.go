// Package loader shares lazily created batch loaders within an operation.
package loader

import (
	"context"
	"errors"
	"sync"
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

// Reset starts a new cache generation for subsequent factory calls. Existing
// handles and in-flight batches stay in the generation that created them.
func Reset(ctx context.Context) {
	s := ctx.Value(scopeKey{}).(*scope)
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.instances)
}

// Factory returns the loader for a data source in the current scope.
type Factory[S comparable, K comparable, V any] func(context.Context, S) *Loader[K, V]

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

// NewGrouped preserves query order within each key. A key with no rows
// gets an empty result, so callers can distinguish it from a failed query.
func NewGrouped[S comparable, K comparable, R any](
	query func(S, context.Context, []K) ([]R, error),
	key func(R) K,
) Factory[S, K, []R] {
	return New(func(ctx context.Context, source S, keys []K) (map[K][]R, error) {
		rows, err := query(source, ctx, keys)
		if err != nil {
			return nil, err
		}
		groups := make(map[K][]R, len(keys))
		for _, k := range keys {
			groups[k] = nil
		}
		for _, row := range rows {
			k := key(row)
			groups[k] = append(groups[k], row)
		}
		return groups, nil
	})
}

// New declares a batch loader. Each declaration gets its own cache, even if
// two declarations use the same fetch function.
func New[S comparable, K comparable, V any](
	fetch func(context.Context, S, []K) (map[K]V, error),
) Factory[S, K, V] {
	return func(ctx context.Context, source S) *Loader[K, V] {
		s := ctx.Value(scopeKey{}).(*scope)
		key := instanceKey{declaration: &fetch, source: source}
		s.mu.Lock()
		defer s.mu.Unlock()
		if cached, ok := s.instances[key]; ok {
			return cached.(*Loader[K, V])
		}
		l := &Loader[K, V]{
			fetch: func(ctx context.Context, keys []K) (map[K]V, error) {
				return fetch(ctx, source, keys)
			},
			cache: make(map[K]func() Result[V]),
		}
		s.instances[key] = l
		return l
	}
}

// ErrNotFound indicates a key omitted from a successful indexed query.
var ErrNotFound = errors.New("loader: not found")

// Result keeps a missing row or failed batch local to the affected keys.
type Result[V any] struct {
	Value V
	Err   error
}

// Loader fetches explicitly supplied keys and shares in-flight and completed
// results in this operation. No background workers or dispatch timers.
type Loader[K comparable, V any] struct {
	fetch func(context.Context, []K) (map[K]V, error)
	mu    sync.Mutex
	cache map[K]func() Result[V]
}

// Prime caches a value unless the key was already requested.
func (l *Loader[K, V]) Prime(key K, value V) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := l.cache[key]; ok {
		return false
	}
	l.cache[key] = func() Result[V] { return Result[V]{Value: value} }
	return true
}

// Load resolves one key, sharing the cache with LoadMany.
func (l *Loader[K, V]) Load(ctx context.Context, key K) (V, error) {
	result := l.LoadMany(ctx, []K{key})[key]
	return result.Value, result.Err
}

// LoadMany dispatches the missing keys together, preserving first-seen order
// and bounding the number of parameters in each query.
func (l *Loader[K, V]) LoadMany(ctx context.Context, keys []K) map[K]Result[V] {
	const capacity = 500
	pending := make([]func() Result[V], len(keys))
	l.mu.Lock()
	for i := 0; i < len(keys); {
		batch := make([]K, 0, min(capacity, len(keys)-i))
		fetch := sync.OnceValues(func() (map[K]V, error) {
			return l.fetch(ctx, batch)
		})
		for ; i < len(keys) && len(batch) < capacity; i++ {
			k := keys[i]
			if l.cache[k] == nil {
				batch = append(batch, k)
				l.cache[k] = func() Result[V] {
					rows, err := fetch()
					value, found := rows[k]
					if err == nil && !found {
						err = ErrNotFound
					}
					return Result[V]{Value: value, Err: err}
				}
			}
			pending[i] = l.cache[k]
		}
	}
	l.mu.Unlock()

	// All keys are reserved before running any query. Overlapping callers
	// can execute a shared batch without holding the cache lock.
	results := make(map[K]Result[V], len(keys))
	for i, k := range keys {
		results[k] = pending[i]()
	}
	return results
}
