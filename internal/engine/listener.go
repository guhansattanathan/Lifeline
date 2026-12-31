package engine

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"
)

// Runtime.mu protects the registry, socket ownership and dispatch. Each staged
// or active generation holds one reference per binding. Connections retain
// their compiled listener independently of the listening socket.
type binding struct {
	network, address string
}

type managedSocket struct {
	net.Listener
	binding binding
	refs    int
	started bool
	current *compiledListener
	stopped chan struct{}
}

type listenerSet map[*managedSocket]*compiledListener

type listenerManager struct {
	sockets     map[binding]*managedSocket
	active      listenerSet
	connections map[string]uint64
	total       uint64
	// The proxy borrows the connection for the duration of the call. Until a
	// proxy is installed the accept loop closes connections without reading.
	serve func(net.Conn, *compiledListener)
}

func bindings(l *compiledListener) []binding {
	if l.Network == "tcp" {
		// Go's generic wildcard can silently fall back to one address family.
		// Require both families for an explicit dual-stack listener.
		return []binding{{"tcp4", endpoint("0.0.0.0", l.Port)}, {"tcp6", endpoint("::", l.Port)}}
	}
	return []binding{{l.Network, l.Endpoint}}
}

func (r *Runtime) stageListeners(ctx context.Context, cfg *compiledConfig) (listenerSet, error) {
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
	return next, nil
}

// Serialize binds separately so opening a socket never blocks live dispatch.
func (r *Runtime) reserve(ctx context.Context, b binding) (*managedSocket, error) {
	r.bindMu.Lock()
	defer r.bindMu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	if r.closing {
		r.mu.Unlock()
		return nil, ErrClosed
	}
	if s := r.listeners.sockets[b]; s != nil {
		s.refs++
		r.mu.Unlock()
		return s, nil
	}
	r.mu.Unlock()
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, b.network, b.address)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closing {
		ln.Close()
		return nil, ErrClosed
	}
	s := &managedSocket{Listener: ln, binding: b, refs: 1, stopped: make(chan struct{})}
	r.listeners.sockets[b] = s
	return s, nil
}

func (r *Runtime) dropLocked(set listenerSet) {
	for s := range set {
		s.refs--
		if s.refs == 0 && !r.closing {
			r.closeSocketLocked(s)
		}
	}
}

func (r *Runtime) closeSocketLocked(s *managedSocket) {
	delete(r.listeners.sockets, s.binding)
	close(s.stopped)
	s.Close()
}

// Stop admission even when a pending transaction also owns a binding.
// Its eventual Activate or Discard only releases the remaining references.
func (r *Runtime) stopListenersLocked() {
	r.activateLocked(nil)
	for _, s := range r.listeners.sockets {
		r.closeSocketLocked(s)
	}
}

func (r *Runtime) activateLocked(next listenerSet) {
	for s := range r.listeners.active {
		s.current = nil
	}
	r.dropLocked(r.listeners.active)
	r.listeners.active = next
	for s, l := range next {
		s.current = l
		if !s.started {
			s.started = true
			r.inFlight++
			go r.accept(s)
		}
	}
}

func (r *Runtime) accept(s *managedSocket) {
	defer r.release()
	var retry time.Duration
	for {
		conn, err := s.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			// Back off on resource exhaustion without delaying shutdown.
			retry = min(max(5*time.Millisecond, retry*2), time.Second)
			select {
			case <-s.stopped:
				return
			case <-time.After(retry):
				continue
			}
		}
		retry = 0
		r.mu.Lock()
		l := s.current
		handler := r.listeners.serve
		if l == nil || r.closing || (l.MaxConnections != 0 && r.listeners.connections[l.ID] >= uint64(l.MaxConnections)) {
			r.mu.Unlock()
			conn.Close()
			continue
		}
		r.listeners.total++
		if handler == nil {
			r.mu.Unlock()
			conn.Close()
			continue
		}
		r.listeners.connections[l.ID]++
		r.inFlight++
		r.mu.Unlock()
		go r.dispatch(conn, l, handler)
	}
}

func (r *Runtime) dispatch(conn net.Conn, l *compiledListener, handler func(net.Conn, *compiledListener)) {
	defer func() {
		conn.Close()
		r.mu.Lock()
		r.listeners.connections[l.ID]--
		if r.listeners.connections[l.ID] == 0 {
			delete(r.listeners.connections, l.ID)
		}
		r.doneLocked()
		r.mu.Unlock()
	}()
	handler(conn, l)
}
