// Package backend tracks pool membership, health and connection reservations.
// It delegates selection among eligible servers to the configured balancer.
package backend

import (
	"context"
	"sync"

	"github.com/guhansattanathan/LifelineLB/internal/engine/affinity"
	"github.com/guhansattanathan/LifelineLB/internal/engine/balancer"
	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
)

// Manager serializes generation changes with admission. Only nonzero counts
// survive outside the current configuration, until the last lease is released.
type Manager struct {
	mu      sync.RWMutex
	current *Generation
	pools   map[string]uint64
	servers map[memberKey]uint64
	stopped bool
	drained chan struct{}
}

func New() *Manager {
	return &Manager{
		pools:   make(map[string]uint64),
		servers: make(map[memberKey]uint64),
		drained: make(chan struct{}),
	}
}

// Generation is pinned alongside its immutable configuration by the runtime.
type Generation struct {
	activated bool
	manager   *Manager
	ordered   []*Pool
	pools     map[string]*Pool
}

func (m *Manager) Prepare(ctx context.Context, cfg *plan.Configuration) (*Generation, error) {
	g := &Generation{manager: m, pools: make(map[string]*Pool, len(cfg.Pools))}
	for i := range cfg.Pools {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		spec := &cfg.Pools[i]
		p := &Pool{generation: g, spec: spec, byID: make(map[string]*member, len(spec.Servers))}
		p.selector = balancer.New(spec.Algorithm)
		p.sessions = affinity.New(spec.Affinity)
		for j := range spec.Servers {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			s := &spec.Servers[j]
			v := &member{spec: s, key: memberKey{spec.ID, s.ID, s.Endpoint}}
			p.members = append(p.members, v)
			p.byID[s.ID] = v
		}
		g.ordered = append(g.ordered, p)
		g.pools[spec.ID] = p
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return g, nil
}

// Activate inherits the latest observations at commit, never at preparation.
// Discarding a staged generation requires no cleanup. The runtime calls this once.
func (g *Generation) Activate() {
	m := g.manager
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopped || g.activated {
		return
	}
	g.activated = true
	if old := m.current; old != nil {
		for _, p := range g.ordered {
			if prev := old.pools[p.spec.ID]; prev != nil {
				p.inherit(prev)
			}
		}
	}
	m.current = g
}

func (g *Generation) Pool(id string) *Pool { return g.pools[id] }

// Stop prevents further admissions and waits asynchronously for all generations.
func (m *Manager) Stop() <-chan struct{} {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.stopped {
		m.stopped = true
		m.current = nil
		if len(m.pools) == 0 {
			close(m.drained)
		}
	}
	return m.drained
}
