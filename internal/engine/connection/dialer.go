package connection

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"sync"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
)

// tls.Dialer derives the verification name from the endpoint unless the
// policy supplies one. Its timeout includes DNS, TCP setup and the handshake.
func dialer(p *plan.Pool) func(context.Context, string, string) (net.Conn, error) {
	d := &net.Dialer{Timeout: p.ConnectTimeout}
	if p.TLSEnabled {
		return (&tls.Dialer{NetDialer: d, Config: p.TLS}).DialContext
	}
	return d.DialContext
}

// Dial keeps the reservation until Close or context cancellation. The context
// must live for the stream's lifetime. The caller can set stream deadlines.
func (r *Reservation) Dial(ctx context.Context) (net.Conn, error) {
	p := r.upstream.spec
	if p.Protocol != domain.ProtocolTCP {
		r.release()
		return nil, ErrProtocol
	}
	start := time.Now()
	c, err := dialer(p)(ctx, "tcp", r.lease.Server().Endpoint)
	if ctx.Err() == nil && p.Check != nil && p.Check.PassiveEnabled {
		r.lease.ObserveTraffic(err == nil)
	}
	if err != nil {
		if ctx.Err() == nil {
			r.lease.ForgetSession()
		}
		r.release()
		return nil, err
	}
	r.lease.ObserveResponse(time.Since(start))
	stream := &stream{Conn: c, reservation: r}
	stream.stop = context.AfterFunc(ctx, func() { stream.close() })
	return stream, nil
}

type stream struct {
	net.Conn
	reservation *Reservation
	stop        func() bool
	once        sync.Once
	err         error
}

func (s *stream) Close() error {
	s.stop()
	return s.close()
}

func (s *stream) close() error {
	s.once.Do(func() { s.err = s.Conn.Close(); s.reservation.release() })
	return s.err
}

func (s *stream) CloseWrite() error {
	if c, ok := s.Conn.(interface{ CloseWrite() error }); ok {
		return c.CloseWrite()
	}
	return errors.ErrUnsupported
}
