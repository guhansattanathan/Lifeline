// Package listener manages staged socket bindings and connection dispatch.
package listener

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"

	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
)

var ErrClosed = errors.New("listener manager is closed")

type listenerSet map[*managedSocket]*plan.Listener

// Manager owns listening sockets and dispatches accepted connections.
// mu protects socket references, the active generation, and connection counts.
type Manager struct {
	mu, bindMu  sync.Mutex
	closing     bool
	work        int
	drained     chan struct{}
	sockets     map[binding]*managedSocket
	active      listenerSet
	connections map[string]uint64
	total       uint64
	// The proxy borrows the connection for the duration of the call. Until a
	// proxy is installed the accept loop closes connections without reading.
	serve func(net.Conn, *plan.Listener)
}

func New(serve func(net.Conn, *plan.Listener)) *Manager {
	return &Manager{
		sockets:     make(map[binding]*managedSocket),
		connections: make(map[string]uint64),
		serve:       serve,
		drained:     make(chan struct{}),
	}
}

// Prepared holds one reference to each binding until activation or discard.
type Prepared struct {
	manager *Manager
	sockets listenerSet
	handler func(net.Conn, *plan.Listener)
}

// Handle installs a generation-specific handler when these bindings activate.
// Configure it before handing the prepared set to the publisher.
func (p *Prepared) Handle(handler func(net.Conn, *plan.Listener)) { p.handler = handler }

func (p *Prepared) Activate() { p.finish(true) }
func (p *Prepared) Discard()  { p.finish(false) }
func (p *Prepared) finish(publish bool) {
	m := p.manager
	m.mu.Lock()
	defer m.mu.Unlock()
	if p.sockets == nil {
		return
	}
	if publish && !m.closing {
		if p.handler != nil {
			m.serve = p.handler
		}
		m.activateLocked(p.sockets)
	} else {
		m.dropLocked(p.sockets)
	}
	p.sockets = nil
}

// Prepare reserves sockets without publishing a new dispatch target.
func (r *Manager) Prepare(ctx context.Context, cfg *plan.Configuration) (*Prepared, error) {
	next := make(listenerSet)
	for i := range cfg.Listeners {
		l := &cfg.Listeners[i]
		if !l.IsEnabled {
			continue
		}
		for _, b := range bindings(l) {
			socket, err := r.reserve(ctx, b)
			if err != nil {
				r.mu.Lock()
				r.dropLocked(next)
				r.mu.Unlock()
				return nil, fmt.Errorf("listener %q (%s %s): %w", l.ID, b.network, b.address, err)
			}
			next[socket] = l
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closing || ctx.Err() != nil {
		r.dropLocked(next)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return nil, ErrClosed
	}
	return &Prepared{manager: r, sockets: next}, nil
}

func (r *Manager) activateLocked(next listenerSet) {
	for s := range r.active {
		s.current = nil
	}
	r.dropLocked(r.active)
	r.active = next
	for s, l := range next {
		s.current = l
		if !s.started {
			s.started = true
			r.work++
			go r.accept(s)
		}
	}
}

// Stop closes all bindings, including staged ones. The returned channel closes
// after every accept loop and dispatched connection has finished.
func (r *Manager) Stop() <-chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.closing {
		r.closing = true
		r.serve = nil
		r.activateLocked(nil)
		for _, s := range r.sockets {
			r.closeSocketLocked(s)
		}
		if r.work == 0 {
			close(r.drained)
		}
	}
	return r.drained
}

func (r *Manager) doneLocked() {
	r.work--
	if r.closing && r.work == 0 {
		close(r.drained)
	}
}

// Connections includes handlers draining after a listener was retired.
func (r *Manager) Connections() (active, total uint64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, count := range r.connections {
		active += count
	}
	return active, r.total
}
