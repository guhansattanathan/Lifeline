// Package engine manages the lifetime of LifelineLB runtime configurations.
package engine

import (
	"errors"
	"net/netip"
	"sync"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/control/keystore"
	"github.com/guhansattanathan/LifelineLB/internal/control/monitor"
	"github.com/guhansattanathan/LifelineLB/internal/engine/backend"
	"github.com/guhansattanathan/LifelineLB/internal/engine/balancer"
	"github.com/guhansattanathan/LifelineLB/internal/engine/compiler"
	"github.com/guhansattanathan/LifelineLB/internal/engine/connection"
	"github.com/guhansattanathan/LifelineLB/internal/engine/health"
	"github.com/guhansattanathan/LifelineLB/internal/engine/listener"
	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
	"github.com/guhansattanathan/LifelineLB/internal/engine/proxy"
)

var (
	_ config.Runtime   = (*Runtime)(nil)
	_ monitor.Provider = (*Runtime)(nil)

	ErrClosed    = errors.New("engine is shutting down or stopped")
	ErrNotActive = errors.New("engine has no active configuration")
)

type generation struct {
	*plan.Configuration
	backends    *backend.Generation
	connections *connection.Manager
	http        *proxy.HTTP
}

// Runtime publishes immutable snapshots. A reader keeps its generation alive
// across reloads without holding the publication lock while doing work.
type Runtime struct {
	started   time.Time
	mu        sync.Mutex
	listeners *listener.Manager
	compiler  *compiler.Compiler
	active    *generation
	backends  *backend.Manager
	traffic   proxy.Counters
	health    *health.Scheduler
	checks    *health.Run
	closing   bool
	inFlight  int // preparations and readers
	drained   chan struct{}
}

func New() *Runtime {
	return NewWithKeys(nil)
}

// NewWithKeys enables compilation of TLS termination identities.
func NewWithKeys(keys *keystore.Keys) *Runtime {
	return &Runtime{
		listeners: listener.New(nil),
		backends:  backend.New(),
		health:    health.NewScheduler(),
		compiler:  compiler.New(keys),
		started:   time.Now(),
		drained:   make(chan struct{}),
	}
}

// SelectBackend reserves capacity in the active configuration. Only IP hash
// requires a client address. Callers must release every successful selection.
func (r *Runtime) SelectBackend(poolID string, ip netip.Addr) (*backend.Lease, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closing {
		return nil, ErrClosed
	}
	if r.active == nil {
		return nil, ErrNotActive
	}
	pool := r.active.backends.Pool(poolID)
	if pool == nil {
		return nil, balancer.ErrNoBackend
	}
	return pool.Select(ip)
}
