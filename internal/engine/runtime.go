// Package engine manages the lifetime of LifelineLB runtime configurations.
package engine

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/control/keystore"
	"github.com/guhansattanathan/LifelineLB/internal/control/monitor"
)

var (
	_ config.Runtime   = (*Runtime)(nil)
	_ monitor.Provider = (*Runtime)(nil)

	ErrClosed    = errors.New("engine is shutting down or stopped")
	ErrNotActive = errors.New("engine has no active configuration")
)

// Runtime publishes immutable snapshots. A reader keeps its generation alive
// across reloads without holding the publication lock while doing work.
type Runtime struct {
	started  time.Time
	mu       sync.Mutex
	keys     *keystore.Keys
	active   *compiledConfig
	closing  bool
	inFlight int // preparations (through Activate/Discard) and active readers
	drained  chan struct{}
}

func New() *Runtime {
	return NewWithKeys(nil)
}

// NewWithKeys enables compilation of TLS termination identities.
func NewWithKeys(keys *keystore.Keys) *Runtime {
	return &Runtime{keys: keys, started: time.Now(), drained: make(chan struct{})}
}

type prepared struct {
	runtime *Runtime
	next    *compiledConfig
}

// Prepare stages a validated snapshot independently of the caller's storage.
func (r *Runtime) Prepare(ctx context.Context, cfg *config.Snapshot) (config.PreparedConfig, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if cfg == nil {
		return nil, errors.New("nil engine configuration")
	}
	r.mu.Lock()
	if r.closing {
		r.mu.Unlock()
		return nil, ErrClosed
	}
	r.inFlight++
	r.mu.Unlock()

	next, err := r.compile(ctx, cfg)
	if err != nil {
		r.release()
		return nil, err
	}
	return &prepared{runtime: r, next: next}, nil
}

func (p *prepared) Activate() { p.finish(true) }
func (p *prepared) Discard()  { p.finish(false) }

func (p *prepared) finish(publish bool) {
	r := p.runtime
	r.mu.Lock()
	defer r.mu.Unlock()
	if p.next == nil {
		return
	}
	if publish {
		r.active = p.next
	}
	p.next = nil
	r.doneLocked()
}

// acquire pins one generation. Each successful acquisition requires a release.
func (r *Runtime) acquire() (*compiledConfig, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closing {
		return nil, ErrClosed
	}
	if r.active == nil {
		return nil, ErrNotActive
	}
	r.inFlight++
	return r.active, nil
}

func (r *Runtime) release() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.doneLocked()
}

func (r *Runtime) doneLocked() {
	r.inFlight--
	if r.closing && r.inFlight == 0 {
		r.stopLocked()
	}
}

func (r *Runtime) stopLocked() {
	r.active = nil
	close(r.drained)
}

// Shutdown rejects new work and waits for readers and outstanding transactions.
// A timeout ends only the wait. Shutdown can be called again to await completion.
func (r *Runtime) Shutdown(ctx context.Context) error {
	r.mu.Lock()
	if !r.closing {
		r.closing = true
		if r.inFlight == 0 {
			r.stopLocked()
		}
	}
	idle := r.inFlight == 0
	r.mu.Unlock()
	if idle {
		return nil
	}
	select {
	case <-r.drained:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
