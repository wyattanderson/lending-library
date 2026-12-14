package graph

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"math"
	"sync"
	"time"

	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/store"
)

// All sessions on this handler share one deadline timer while subscribed.
type changes struct {
	mu         sync.Mutex
	listeners  map[chan model.WorkshopChange]struct{}
	reschedule chan struct{}
	stop       context.CancelFunc
}

func (c *changes) subscribe(ctx context.Context, s *store.Store) <-chan model.WorkshopChange {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.listeners) == 0 {
		c.listeners = make(map[chan model.WorkshopChange]struct{})
		c.reschedule = make(chan struct{}, 1)
		timerCtx, cancel := context.WithCancel(context.Background())
		c.stop = cancel
		go c.watchDue(timerCtx, s, c.reschedule, time.Now().UnixMicro())
	}
	ch := make(chan model.WorkshopChange, 16)
	c.listeners[ch] = struct{}{}
	context.AfterFunc(ctx, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.remove(ch)
	})
	return ch
}

func (c *changes) remove(ch chan model.WorkshopChange) {
	if _, ok := c.listeners[ch]; ok {
		delete(c.listeners, ch)
		close(ch)
		if len(c.listeners) == 0 {
			c.stop()
		}
	}
}

func (c *changes) publish(event model.WorkshopChange) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for ch := range c.listeners {
		select {
		case ch <- event:
		default:
			// A lagging subscriber must reconnect instead of blocking a committed write.
			c.remove(ch)
		}
	}
	if _, ok := event.(*model.LoanChange); ok && len(c.listeners) > 0 {
		select {
		case c.reschedule <- struct{}{}:
		default:
		}
	}
}

func (c *changes) watchDue(ctx context.Context, s *store.Store, wake <-chan struct{}, start int64) {
	boundary := store.NextDueLoanParams{AfterDue: start, AfterID: math.MinInt64}
	for ctx.Err() == nil {
		next, err := s.NextDueLoan(ctx, boundary)
		var deadline <-chan time.Time
		switch {
		case errors.Is(err, sql.ErrNoRows):
		// Wait for a checkout or extension.
		case err != nil:
			if ctx.Err() != nil {
				return
			}
			slog.ErrorContext(ctx, "read next loan deadline", "error", err)
			deadline = time.After(time.Second)
		default:
			now := time.Now().UnixMicro()
			if next.DueAt < now {
				c.publish(&model.LoanBecameOverdue{Loan: loan(next, now)})
				boundary = store.NextDueLoanParams{AfterDue: next.DueAt, AfterID: next.ID}
				continue
			}
			deadline = time.After(time.Until(instant(next.DueAt).Add(time.Microsecond)))
		}
		// Re-read on expiry so an intervening return or extension wins.
		select {
		case <-ctx.Done():
			return
		case <-wake:
		case <-deadline:
		}
	}
}
