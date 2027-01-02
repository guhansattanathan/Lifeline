// Package health runs backend probes and evaluates per-member health observations.
package health

import (
	"context"
	"sync"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
)

// Observer is scoped to a single backend generation.
type Observer interface {
	RecordProbe(poolID, serverID string, success bool)
}

// Scheduler bounds concurrent network operations across reloads.
type Scheduler struct{ slots chan struct{} }

func NewScheduler() *Scheduler { return &Scheduler{slots: make(chan struct{}, 32)} }

type Run struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// Start is called only on activation. Workers outlive the preparation context.
func (s *Scheduler) Start(cfg *plan.Configuration, observer Observer) *Run {
	ctx, cancel := context.WithCancel(context.Background())
	r := &Run{cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(r.done)
		var workers sync.WaitGroup
		defer workers.Wait()
		for i := range cfg.Pools {
			p := &cfg.Pools[i]
			if !p.IsEnabled || p.Check == nil || !p.Check.IsEnabled || !p.Check.ActiveEnabled {
				continue
			}
			for j := range p.Servers {
				if ctx.Err() != nil {
					return
				}
				v := &p.Servers[j]
				if !v.IsEnabled || v.ProbeEndpoint == "" {
					continue
				}
				workers.Go(func() { s.watch(ctx, p, v, observer) })
			}
		}
	}()
	return r
}

// Stop cancels queued probes, in-progress network operations and interval waits.
func (r *Run) Stop() <-chan struct{} {
	r.cancel()
	return r.done
}

// A member has at most one outstanding probe. Slow probes never build a backlog.
func (s *Scheduler) watch(ctx context.Context, p *plan.Pool, v *plan.Server, observer Observer) {
	for {
		select {
		case <-ctx.Done():
			return
		case s.slots <- struct{}{}:
		}
		start := time.Now()
		ok := probe(ctx, p, v)
		<-s.slots
		if ctx.Err() != nil {
			return
		}
		observer.RecordProbe(p.ID, v.ID, ok)
		select {
		case <-ctx.Done():
			return
		case <-time.After(p.Check.Interval - time.Since(start)):
		}
	}
}
