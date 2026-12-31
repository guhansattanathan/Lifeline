// Package engine manages the lifetime of LifelineLB runtime configurations.
package engine

import (
	"errors"
	"sync"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/control/keystore"
	"github.com/guhansattanathan/LifelineLB/internal/control/monitor"
	"github.com/guhansattanathan/LifelineLB/internal/engine/backend"
	"github.com/guhansattanathan/LifelineLB/internal/engine/compiler"
	"github.com/guhansattanathan/LifelineLB/internal/engine/listener"
	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
)

var (
	_ config.Runtime   = (*Runtime)(nil)
	_ monitor.Provider = (*Runtime)(nil)

	ErrClosed    = errors.New("engine is shutting down or stopped")
	ErrNotActive = errors.New("engine has no active configuration")
)

type generation struct {
	*plan.Configuration
	backends *backend.Generation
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
		compiler:  compiler.New(keys),
		started:   time.Now(),
		drained:   make(chan struct{}),
	}
}
