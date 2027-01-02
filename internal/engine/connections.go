package engine

import (
	"context"
	"net"
	"net/http"
	"net/netip"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine/connection"
)

// Pin the pool and transport from the same generation. Network I/O begins
// only after the publication lock is released.
func (r *Runtime) reserveConnection(ctx context.Context, poolID string, ip netip.Addr, req *http.Request) (*connection.Reservation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closing {
		return nil, ErrClosed
	}
	if r.active == nil {
		return nil, ErrNotActive
	}
	if req != nil {
		return r.active.connections.ReserveHTTP(poolID, ip, req)
	}
	return r.active.connections.Reserve(poolID, domain.ProtocolTCP, ip)
}

// DialBackend selects a TCP backend. Close the stream when finished.
// Canceling ctx also closes the stream and releases its capacity.
func (r *Runtime) DialBackend(ctx context.Context, poolID string, ip netip.Addr) (net.Conn, error) {
	reservation, err := r.reserveConnection(ctx, poolID, ip, nil)
	if err != nil {
		return nil, err
	}
	return reservation.Dial(ctx)
}

// RoundTripBackend selects an HTTP backend and sends a single request.
// The caller owns the response body and must close it.
func (r *Runtime) RoundTripBackend(poolID string, ip netip.Addr, req *http.Request) (*http.Response, error) {
	if req == nil {
		return nil, connection.ErrRequest
	}
	reservation, err := r.reserveConnection(req.Context(), poolID, ip, req)
	if err != nil {
		if req.Body != nil {
			req.Body.Close()
		}
		return nil, err
	}
	return reservation.RoundTrip(req)
}
