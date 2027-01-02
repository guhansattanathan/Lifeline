package backend

import (
	"net/netip"
	"sync"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine/affinity"
	"github.com/guhansattanathan/LifelineLB/internal/engine/balancer"
	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
)

// Candidate exposes a read-only plan and a point-in-time connection count.
type Candidate = balancer.Candidate

func room(active uint64, limit uint32) bool { return limit == 0 || active < uint64(limit) }

func (p *Pool) available(v *member) bool {
	if !v.spec.IsEnabled || v.draining {
		return false
	}
	active := p.generation.manager.servers[v.key]
	if v.health.Status == Unhealthy && !v.health.RetryAllowed(active, time.Now()) {
		return false
	}
	if v.health.Status == Unknown && p.spec.Check != nil && p.spec.Check.ActiveEnabled {
		return false
	}
	return room(active, v.spec.MaxConnections)
}

func (p *Pool) hasRoom() bool {
	return p.spec.IsEnabled && room(p.generation.manager.pools[p.spec.ID], p.spec.MaxConnections)
}

func (p *Pool) hasPrimary() bool {
	for _, s := range p.spec.Primary {
		if p.available(p.byID[s.ID]) {
			return true
		}
	}
	return false
}

// Candidates returns primaries in configuration order, or backups only when
// no primary is eligible. The caller may reorder its own slice.
func (p *Pool) Candidates() []Candidate {
	m := p.generation.manager
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.current != p.generation || !p.hasRoom() {
		return nil
	}
	return p.candidates(nil)
}

func (p *Pool) candidates(out []Candidate) []Candidate {
	m := p.generation.manager
	for _, group := range [][]*plan.Server{p.spec.Primary, p.spec.Backup} {
		for _, s := range group {
			v := p.byID[s.ID]
			if p.available(v) {
				out = append(out, Candidate{Server: s, Active: m.servers[v.key]})
			}
		}
		if len(out) > 0 {
			break
		}
	}
	return out
}

// Select chooses and reserves one eligible member in one critical section.
// The caller must release the lease even if dialing fails.
func (p *Pool) Select(ip netip.Addr) (*Lease, error) {
	return p.SelectSession(ip, nil)
}

// SelectSession accepts a cookie value only for an HTTP request. A non-nil
// empty value requests a new cookie. Hits do not advance the balancer.
func (p *Pool) SelectSession(ip netip.Addr, cookie *string) (*Lease, error) {
	m := p.generation.manager
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.current != p.generation || !p.hasRoom() {
		return nil, balancer.ErrNoBackend
	}
	key, sticky := p.sessions.Key(ip, cookie)
	var now time.Time
	if sticky {
		now = time.Now()
		if b := p.sessions.Lookup(key, now); b != nil {
			v := p.byID[b.ServerID]
			if v != nil && v.spec.Endpoint == b.Endpoint && p.canReserve(v) {
				l := p.reserveLocked(v)
				l.binding = b
				return l, nil
			}
		}
	}
	p.scratch = p.candidates(p.scratch[:0])
	server, err := p.selector.Select(p.scratch, ip)
	if err != nil {
		return nil, err
	}
	l := p.reserveLocked(p.byID[server.ID])
	if sticky {
		l.binding = p.sessions.Bind(key, server.ID, server.Endpoint, now)
		if cookie != nil && p.spec.Affinity.Type == domain.AffinityCookie {
			l.newCookie = l.binding.Key
		}
	}
	return l, nil
}

func (p *Pool) canReserve(v *member) bool {
	return p.available(v) && (!v.spec.IsBackup || !p.hasPrimary())
}

// Reserve rechecks both capacity limits and backup priority atomically.
// A failed reservation means the caller should refresh its candidates.
func (p *Pool) Reserve(id string) (*Lease, bool) {
	m := p.generation.manager
	m.mu.Lock()
	defer m.mu.Unlock()
	v := p.byID[id]
	if m.current != p.generation || v == nil || !p.hasRoom() || !p.canReserve(v) {
		return nil, false
	}
	return p.reserveLocked(v), true
}

func (p *Pool) reserveLocked(v *member) *Lease {
	m := p.generation.manager
	m.pools[p.spec.ID]++
	m.servers[v.key]++
	return &Lease{manager: m, key: v.key, server: v.spec, pool: p}
}

// Lease holds one pool slot and one member slot, even across reloads.
type Lease struct {
	binding   *affinity.Binding
	newCookie string
	pool      *Pool
	observed  bool
	reported  bool
	once      sync.Once
	manager   *Manager
	key       memberKey
	server    *plan.Server
}

func (l *Lease) Server() *plan.Server { return l.server }

func (l *Lease) NewCookie() string { return l.newCookie }

// ForgetSession allows a fresh selection after a failed backend connection.
func (l *Lease) ForgetSession() {
	if l.binding == nil {
		return
	}
	m := l.manager
	m.mu.Lock()
	defer m.mu.Unlock()
	if l.pool != nil && m.current == l.pool.generation {
		l.pool.sessions.Forget(l.binding)
	}
}

// ObserveTraffic records one outcome for an admitted operation. Client
// cancellation and local admission failures are not backend failures.
func (l *Lease) ObserveTraffic(success bool) {
	m := l.manager
	m.mu.Lock()
	defer m.mu.Unlock()
	if l.reported || l.pool == nil || m.current != l.pool.generation {
		return
	}
	l.reported = true
	p := l.pool
	if p.spec.Check != nil && p.spec.Check.PassiveEnabled {
		p.byID[l.key.id].health.Traffic(p.spec.Check, success, time.Now())
	}
}

// ObserveResponse accepts one successful timing before release. Late samples
// from a retired configuration cannot affect its replacement.
func (l *Lease) ObserveResponse(elapsed time.Duration) {
	m := l.manager
	m.mu.Lock()
	defer m.mu.Unlock()
	if elapsed <= 0 || l.observed || l.pool == nil || m.current != l.pool.generation {
		return
	}
	l.observed = true
	l.pool.selector.Observe(l.server, elapsed)
}

func (l *Lease) Release() {
	l.once.Do(func() {
		m := l.manager
		m.mu.Lock()
		defer m.mu.Unlock()
		l.pool = nil
		m.servers[l.key]--
		if m.servers[l.key] == 0 {
			delete(m.servers, l.key)
		}
		m.pools[l.key.pool]--
		if m.pools[l.key.pool] == 0 {
			delete(m.pools, l.key.pool)
		}
		if m.stopped && len(m.pools) == 0 {
			close(m.drained)
		}
	})
}
