package sources

import (
	"context"
	"sync"
	"time"
)

// Pacer limits a source's outbound calls to a steady rate with bounded
// concurrency, so a sync stays well under each API's limits.
type Pacer struct {
	mu       sync.Mutex
	next     time.Time
	interval time.Duration
	sem      chan struct{}
}

// NewPacer allows perSecond calls per second with at most concurrent in flight.
// perSecond <= 0 disables the rate limit (tests).
func NewPacer(perSecond, concurrent int) *Pacer {
	p := &Pacer{sem: make(chan struct{}, max(1, concurrent))}
	if perSecond > 0 {
		p.interval = time.Second / time.Duration(perSecond)
	}
	return p
}

// Do waits for a slot, then runs fn.
func (p *Pacer) Do(ctx context.Context, fn func() error) error {
	select {
	case p.sem <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-p.sem }()
	p.mu.Lock()
	now := time.Now()
	at := p.next
	if at.Before(now) {
		at = now
	}
	p.next = at.Add(p.interval)
	p.mu.Unlock()
	if wait := time.Until(at); wait > 0 {
		t := time.NewTimer(wait)
		select {
		case <-t.C:
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		}
	}
	return fn()
}
