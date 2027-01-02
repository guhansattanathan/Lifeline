// Package connection owns upstream TCP streams and HTTP transports. A manager
// belongs to one compiled generation and never opens sockets during preparation.
package connection

import (
	"errors"
	"net/http"
	"net/netip"
	"sync/atomic"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine/affinity"
	"github.com/guhansattanathan/LifelineLB/internal/engine/backend"
	"github.com/guhansattanathan/LifelineLB/internal/engine/balancer"
	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
)

var ErrProtocol = errors.New("incompatible backend pool protocol")

type Manager struct {
	pools map[string]*upstream
}

type upstream struct {
	spec    *plan.Pool
	pool    *backend.Pool
	http    *http.Transport
	retired atomic.Bool
}

func New(cfg *plan.Configuration, backends *backend.Generation) *Manager {
	m := &Manager{pools: make(map[string]*upstream, len(cfg.Pools))}
	for i := range cfg.Pools {
		p := &cfg.Pools[i]
		u := &upstream{spec: p, pool: backends.Pool(p.ID)}
		if p.IsEnabled && p.Protocol == domain.ProtocolHTTP {
			u.http = newTransport(p)
		}
		m.pools[p.ID] = u
	}
	return m
}

// Reservation separates atomic admission from potentially blocking network I/O.
// Consume it once with Dial or RoundTrip. Both take ownership of the lease.
type Reservation struct {
	upstream *upstream
	lease    *backend.Lease
}

func (m *Manager) Reserve(poolID string, protocol domain.Protocol, ip netip.Addr) (*Reservation, error) {
	return m.reserve(poolID, protocol, ip, nil)
}

func (m *Manager) ReserveHTTP(poolID string, ip netip.Addr, req *http.Request) (*Reservation, error) {
	return m.reserve(poolID, domain.ProtocolHTTP, ip, req)
}

func (m *Manager) reserve(poolID string, protocol domain.Protocol, ip netip.Addr, req *http.Request) (*Reservation, error) {
	u := m.pools[poolID]
	if u == nil || u.retired.Load() {
		return nil, balancer.ErrNoBackend
	}
	if u.spec.Protocol != protocol {
		return nil, ErrProtocol
	}
	var token *string
	if policy := u.spec.Affinity; req != nil && policy != nil && policy.Type == domain.AffinityCookie {
		value := affinity.Token(req, policy.CookieName)
		token = &value
	}
	l, err := u.pool.SelectSession(ip, token)
	if err != nil {
		return nil, err
	}
	return &Reservation{upstream: u, lease: l}, nil
}

// Retire stops reuse of idle sockets. Already admitted requests may still
// start after retirement, so their completion also sweeps the idle pool.
func (m *Manager) Retire() {
	for _, u := range m.pools {
		u.retired.Store(true)
		if u.http != nil {
			u.http.CloseIdleConnections()
		}
	}
}

func (r *Reservation) release() {
	if u := r.upstream; u.http != nil && u.retired.Load() {
		u.http.CloseIdleConnections()
	}
	r.lease.Release()
}
