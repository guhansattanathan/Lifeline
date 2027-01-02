package backend

import (
	"crypto/tls"
	"reflect"
	"slices"

	"github.com/guhansattanathan/LifelineLB/internal/engine/affinity"
	"github.com/guhansattanathan/LifelineLB/internal/engine/balancer"
	"github.com/guhansattanathan/LifelineLB/internal/engine/health"
	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
)

type Health = health.Status

const (
	Unknown   = health.Unknown
	Healthy   = health.Healthy
	Unhealthy = health.Unhealthy
)

type memberKey struct{ pool, id, endpoint string }
type member struct {
	spec     *plan.Server
	key      memberKey
	health   health.State
	draining bool
}

type Pool struct {
	sessions   *affinity.Table
	selector   *balancer.Selector
	scratch    []Candidate
	generation *Generation
	spec       *plan.Pool
	members    []*member
	byID       map[string]*member
}

// Policy IDs may remain stable when trust or verification settings change.
func sameTLS(a, b *tls.Config) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.ServerName == b.ServerName && a.MinVersion == b.MinVersion &&
		a.MaxVersion == b.MaxVersion && slices.Equal(a.CipherSuites, b.CipherSuites) &&
		(a.RootCAs == b.RootCAs || (a.RootCAs != nil && b.RootCAs != nil && a.RootCAs.Equal(b.RootCAs)))
}

func (p *Pool) inherit(old *Pool) {
	compatible := p.spec.Protocol == old.spec.Protocol && p.spec.TLSEnabled == old.spec.TLSEnabled &&
		sameTLS(p.spec.TLS, old.spec.TLS) && sameTLS(p.spec.ProbeTLS, old.spec.ProbeTLS) &&
		reflect.DeepEqual(p.spec.Check, old.spec.Check)
	if compatible && p.spec.IsEnabled && old.spec.IsEnabled {
		p.selector.Inherit(old.selector, p.spec, old.spec)
		if p.sessions.Compatible(old.sessions) {
			p.sessions = old.sessions
		}
	}
	for _, v := range p.members {
		prev := old.byID[v.key.id]
		if prev == nil || prev.key != v.key || !p.spec.IsEnabled || !v.spec.IsEnabled || !old.spec.IsEnabled || !prev.spec.IsEnabled {
			continue
		}
		v.draining = prev.draining
		if compatible && v.spec.ProbeEndpoint == prev.spec.ProbeEndpoint {
			v.health = prev.health
		}
	}
}

// SetHealth receives a final health decision, after any probe thresholds.
// A late result from a retired pool cannot overwrite a new observation.
func (p *Pool) SetHealth(id string, status Health) bool {
	if status > Unhealthy {
		return false
	}
	return p.update(id, func(v *member) { v.health = health.State{Status: status} })
}

// RecordProbe applies thresholds only if this generation is still active.
func (g *Generation) RecordProbe(poolID, serverID string, success bool) {
	if p := g.Pool(poolID); p != nil {
		p.update(serverID, func(v *member) { v.health.Probe(p.spec.Check, success) })
	}
}

// SetDraining excludes the member from new reservations without closing leases.
func (p *Pool) SetDraining(id string, draining bool) bool {
	return p.update(id, func(v *member) { v.draining = draining })
}

func (p *Pool) update(id string, change func(*member)) bool {
	m := p.generation.manager
	m.mu.Lock()
	defer m.mu.Unlock()
	v := p.byID[id]
	if m.current != p.generation || v == nil || !p.spec.IsEnabled || !v.spec.IsEnabled {
		return false
	}
	change(v)
	return true
}
