package engine

import (
	"context"
	"errors"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/engine/listener"
)

type prepared struct {
	runtime *Runtime
	next    *generation
	sockets *listener.Prepared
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

	next, err := r.compiler.Compile(ctx, cfg)
	if err != nil {
		r.release()
		return nil, err
	}
	pools, err := r.backends.Prepare(ctx, next)
	if err != nil {
		r.release()
		return nil, err
	}
	sockets, err := r.listeners.Prepare(ctx, next)
	if err != nil {
		if errors.Is(err, listener.ErrClosed) {
			err = ErrClosed
		}
		r.release()
		return nil, err
	}
	p := &prepared{runtime: r, next: &generation{Configuration: next, backends: pools}, sockets: sockets}
	if err := ctx.Err(); err != nil {
		p.Discard()
		return nil, err
	}
	return p, nil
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
	if publish && !r.closing {
		p.next.backends.Activate()
		r.active = p.next
		p.sockets.Activate()
	} else {
		p.sockets.Discard()
	}
	p.sockets = nil
	p.next = nil
	r.doneLocked()
}
