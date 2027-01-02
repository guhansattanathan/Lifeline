package engine

import "context"

// acquire pins one generation. Each successful acquisition requires a release.
func (r *Runtime) acquire() (*generation, error) {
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
		if r.active != nil {
			r.active.http.Retire()
			r.active.connections.Retire()
		}
		if r.inFlight == 0 {
			r.stopLocked()
		}
	}
	sockets := r.listeners.Stop()
	pools := r.backends.Stop()
	var probes <-chan struct{}
	if r.checks != nil {
		probes = r.checks.Stop()
	}
	r.mu.Unlock()
	for _, done := range []<-chan struct{}{r.drained, sockets, pools, probes} {
		if done == nil {
			continue
		}
		select {
		case <-done:
			continue
		default:
		}
		select {
		case <-done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}
