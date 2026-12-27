package loader_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/wyattanderson/lending-library/internal/framework/loader"
)

func TestIndexedLoader(t *testing.T) {
	type row struct {
		id   int
		name string
	}
	failure := errors.New("query failed")
	query := func(source string, _ context.Context, keys []int) ([]row, error) {
		if source == "offline" {
			return nil, failure
		}
		// A batch query can return a subset of the keys in a different order.
		var rows []row
		for _, id := range keys {
			if id != 2 {
				rows = append(rows, row{id, source})
			}
		}
		slices.Reverse(rows)
		return rows, nil
	}
	byID := loader.NewIndexed(query, func(r row) (int, string) {
		return r.id, r.name + strconv.Itoa(r.id)
	})
	ctx := loader.WithScope(t.Context())
	values := byID(ctx, "item").LoadMany(ctx, []int{1, 2, 3, 1})
	require.ErrorIs(t, values[2].Err, loader.ErrNotFound)
	require.Equal(t, "item1", values[1].Value)
	require.Equal(t, "item3", values[3].Value)
	_, err := byID(ctx, "offline").Load(ctx, 1)
	require.ErrorIs(t, err, failure)
}

func TestGroupedLoader(t *testing.T) {
	failure := errors.New("query failed")
	query := func(source string, _ context.Context, _ []int) ([]int, error) {
		if source == "offline" {
			return nil, failure
		}
		return []int{12, 22, 21, 11}, nil
	}
	grouped := loader.NewGrouped(query, func(value int) int { return value / 10 })
	ctx := loader.WithScope(t.Context())
	groups := grouped(ctx, "online").LoadMany(ctx, []int{2, 3, 1, 2})
	require.Equal(t, []int{22, 21}, groups[2].Value)
	require.Equal(t, []int{12, 11}, groups[1].Value)
	require.Contains(t, groups, 3)
	require.NoError(t, groups[3].Err)
	require.Empty(t, groups[3].Value)
	_, err := grouped(ctx, "offline").Load(ctx, 1)
	require.ErrorIs(t, err, failure)
}

func TestScopeIsolation(t *testing.T) {
	fetch := func(_ context.Context, source string, keys []int) (map[int]string, error) {
		values := make(map[int]string, len(keys))
		for _, key := range keys {
			values[key] = source
		}
		return values, nil
	}
	byID := loader.New(fetch)
	ctx := loader.WithScope(t.Context())
	first := byID(ctx, "first")
	require.True(t, first.Prime(1, "cached"))

	child, cancel := context.WithCancel(ctx)
	defer cancel()
	require.Same(t, first, byID(child, "first"))
	require.NotSame(t, first, byID(loader.WithScope(ctx), "first"))
	require.NotSame(t, first, loader.New(fetch)(ctx, "first"))

	got, err := byID(ctx, "second").Load(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, "second", got)
}

func TestConcurrentFirstUse(t *testing.T) {
	byID := loader.New(func(context.Context, int, []int) (map[int]int, error) {
		return nil, nil
	})
	ctx := loader.WithScope(t.Context())
	var wg sync.WaitGroup
	var primed atomic.Int32
	for i := range 16 {
		wg.Go(func() {
			if byID(ctx, 1).Prime(1, i) {
				primed.Add(1)
			}
		})
	}
	wg.Wait()
	// Only the first caller to prime a key succeeds on a shared loader.
	require.Equal(t, int32(1), primed.Load())
}

func TestOverlappingLoads(t *testing.T) {
	var calls atomic.Int32
	started := make(chan struct{})
	resume := make(chan struct{})
	byID := loader.NewIndexed(func(_ int, _ context.Context, keys []int) ([]int, error) {
		if calls.Add(1) == 1 {
			close(started)
			<-resume
		}
		return keys, nil
	}, func(i int) (int, int) { return i, i })
	ctx := loader.WithScope(t.Context())
	l := byID(ctx, 1)
	done := make(chan map[int]loader.Result[int], 1)
	go func() {
		done <- l.LoadMany(ctx, []int{1, 2, 2})
	}()
	<-started
	require.False(t, l.Prime(2, 999))
	// Reserve a disjoint key while the first group is still fetching.
	require.True(t, l.Prime(3, 30))
	close(resume)
	next := l.LoadMany(ctx, []int{2, 3})
	require.Equal(t, 1, int(calls.Load()))
	require.Equal(t, 2, next[2].Value)
	require.Equal(t, 30, next[3].Value)
	require.Equal(t, next[2], (<-done)[2])
}

func TestBatchCapacity(t *testing.T) {
	var sizes []int
	byID := loader.NewIndexed(func(_ int, _ context.Context, keys []int) ([]int, error) {
		sizes = append(sizes, len(keys))
		return keys, nil
	}, func(i int) (int, int) { return i, i })
	ctx := loader.WithScope(t.Context())
	l := byID(ctx, 1)
	require.True(t, l.Prime(0, -1))
	keys := make([]int, 1004)
	for i := range keys {
		keys[i] = i / 2
	}
	got := l.LoadMany(ctx, keys)
	require.Equal(t, []int{500, 1}, sizes)
	require.Len(t, got, 502)
	require.Equal(t, -1, got[0].Value)
	require.Equal(t, 501, got[501].Value)
}

func TestResetIsolatesInFlightReadsAndMisses(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	byID := loader.New(func(context.Context, int, []int) (map[int]string, error) {
		switch calls.Add(1) {
		case 1:
			return nil, nil
		case 2:
			close(started)
			<-release
			return map[int]string{3: "old"}, nil
		default:
			return map[int]string{1: "inserted", 2: "updated", 3: "new"}, nil
		}
	})
	ctx := loader.WithScope(t.Context())
	old := byID(ctx, 0)
	_, err := old.Load(ctx, 1)
	require.ErrorIs(t, err, loader.ErrNotFound)
	require.True(t, old.Prime(2, "primed"))
	done := make(chan string, 1)
	go func() {
		v, _ := old.Load(ctx, 3)
		done <- v
	}()
	<-started
	loader.Reset(ctx)
	fresh := byID(ctx, 0).LoadMany(ctx, []int{1, 2, 3})
	close(release)
	require.Equal(t, "old", <-done)
	require.Equal(t, "inserted", fresh[1].Value)
	require.Equal(t, "updated", fresh[2].Value)
	require.Equal(t, "new", fresh[3].Value)
	got, err := byID(ctx, 0).Load(ctx, 3)
	require.NoError(t, err)
	require.Equal(t, "new", got)
	require.Equal(t, int32(3), calls.Load())
}
