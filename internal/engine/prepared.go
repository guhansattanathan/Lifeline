package engine

import (
	"context"
	"errors"
	"net"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine/connection"
	"github.com/guhansattanathan/LifelineLB/internal/engine/listener"
	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
	"github.com/guhansattanathan/LifelineLB/internal/engine/proxy"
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
	p := &prepared{runtime: r, sockets: sockets, next: &generation{
		Configuration: next, backends: pools, connections: connection.New(next, pools),
	}}
	tcp := &proxy.TCP{Connections: p.next.connections, Counters: &r.traffic}
	web := proxy.NewHTTP(next, p.next.connections, &r.traffic)
	p.next.http = web
	sockets.Handle(func(c net.Conn, l *plan.Listener) {
		if l.Protocol == domain.ProtocolHTTP {
			web.Serve(c, l)
			return
		}
		tcp.Serve(c, l)
	})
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
	if p.next == nil {
		r.mu.Unlock()
		return
	}
	retired := p.next
	var stopped <-chan struct{}
	if publish && !r.closing {
		retired = r.active
		if r.checks != nil {
			stopped = r.checks.Stop()
		}
		p.next.backends.Activate()
		r.active = p.next
		p.sockets.Activate()
		r.checks = r.health.Start(r.active.Configuration, r.active.backends)
	} else {
		p.sockets.Discard()
	}
	p.sockets = nil
	p.next = nil
	r.mu.Unlock()
	if retired != nil {
		retired.http.Retire()
		retired.connections.Retire()
	}
	if stopped != nil {
		<-stopped
	}
	r.release()
}
