package httpapi

import (
	"context"
	"sync"
	"time"

	"omniquota/internal/quota"
)

// Cache has one writer. Published slices and their values are immutable.
type Cache struct {
	mu    sync.RWMutex
	rows  []quota.Reading
	ready bool
}
type fetchFunc func(context.Context) ([]quota.Reading, error)

func (c *Cache) snapshot() ([]quota.Reading, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.rows, c.ready
}

func (c *Cache) Run(ctx context.Context, interval time.Duration, fetch fetchFunc) {
	for ctx.Err() == nil {
		c.refresh(ctx, fetch)
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

func (c *Cache) refresh(ctx context.Context, fetch fetchFunc) {
	rows, err := fetch(ctx)
	old, ready := c.snapshot()
	if err != nil {
		if !ready {
			return
		}
		rows = append([]quota.Reading(nil), old...)
		for i := range rows {
			rows[i].Stale = true
		}
	} else {
		rows = retainMissing(rows, old, time.Now())
	}
	c.mu.Lock()
	c.rows, c.ready = rows, true
	c.mu.Unlock()
}

// Keep a missing measurement only within its known cycle. A stale
// measurement can be displayed individually but cannot enter an aggregate.
func retainMissing(rows, old []quota.Reading, now time.Time) []quota.Reading {
	type window struct {
		id, provider, scope string
		seconds             int64
	}
	key := func(r quota.Reading) window { return window{r.ID, r.Provider, r.Scope, r.Seconds} }
	// A delayed poll or a window without a percentage must not move
	// observation time backwards or turn the prior value into fresh data.
	previous := map[window]quota.Reading{}
	for _, r := range old {
		if r.Remaining != nil && !r.Observed.After(now.Add(time.Minute)) {
			previous[key(r)] = r
		}
	}
	present := map[window]bool{}
	rows = append([]quota.Reading(nil), rows...)
	for i, r := range rows {
		k := key(r)
		present[k] = true
		prior, ok := previous[k]
		if !ok {
			continue
		}
		older := r.Observed.Before(prior.Observed)
		if older || r.Remaining == nil || r.Observed.After(now.Add(time.Minute)) {
			if prior.Reset.After(now) && (older || r.Reset.IsZero() || r.Reset.Equal(prior.Reset)) {
				prior.Stale = true
				rows[i] = prior
			} else if older {
				rows[i].Remaining = nil
			}
		}
	}
	for _, r := range old {
		if !present[key(r)] && r.Reset.After(now) && r.Remaining != nil {
			r.Stale = true
			rows = append(rows, r)
		}
	}
	return rows
}
