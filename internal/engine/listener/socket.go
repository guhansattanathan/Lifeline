package listener

import (
	"context"
	"net"

	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
)

type managedSocket struct {
	net.Listener
	binding binding
	refs    int
	started bool
	current *plan.Listener
	stopped chan struct{}
}

// Serialize binds separately so opening a socket never blocks live dispatch.
func (r *Manager) reserve(ctx context.Context, b binding) (*managedSocket, error) {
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
	if s := r.sockets[b]; s != nil {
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
	r.sockets[b] = s
	return s, nil
}

func (r *Manager) dropLocked(set listenerSet) {
	for s := range set {
		s.refs--
		if s.refs == 0 && !r.closing {
			r.closeSocketLocked(s)
		}
	}
}

func (r *Manager) closeSocketLocked(s *managedSocket) {
	delete(r.sockets, s.binding)
	close(s.stopped)
	s.Close()
}
