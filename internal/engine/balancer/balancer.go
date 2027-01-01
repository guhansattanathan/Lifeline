// Package balancer selects among eligible servers. The owning pool serializes
// selection, observations and reloads with its capacity reservations.
package balancer

import (
	"errors"
	"net/netip"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
)

var (
	ErrNoBackend = errors.New("no eligible backend")
	ErrClientIP  = errors.New("IP hash requires a valid client IP")
	ErrAlgorithm = errors.New("unsupported balancing algorithm")
)

type Candidate struct {
	Server *plan.Server
	Active uint64
}

// Selector keeps independent scheduling progress for primary and backup tiers.
type Selector struct {
	algorithm       domain.Algorithm
	primary, backup tier
}

type tier struct {
	last    string
	scores  map[string]int64
	latency map[string]time.Duration
}

func New(algorithm domain.Algorithm) *Selector {
	s := &Selector{algorithm: algorithm}
	for _, t := range []*tier{&s.primary, &s.backup} {
		switch algorithm {
		case domain.AlgorithmWeightedRoundRobin:
			t.scores = make(map[string]int64)
		case domain.AlgorithmLeastResponseTime:
			t.latency = make(map[string]time.Duration)
		}
	}
	return s
}

func (s *Selector) group(backup bool) *tier {
	if backup {
		return &s.backup
	}
	return &s.primary
}

// Select expects a single tier in configuration order.
func (s *Selector) Select(c []Candidate, ip netip.Addr) (*plan.Server, error) {
	if len(c) == 0 {
		return nil, ErrNoBackend
	}
	t := s.group(c[0].Server.IsBackup)
	var i int
	switch s.algorithm {
	case domain.AlgorithmRoundRobin:
		i = t.next(c)
	case domain.AlgorithmWeightedRoundRobin:
		i = t.weighted(c)
	case domain.AlgorithmLeastConnections:
		i = t.least(c, false)
	case domain.AlgorithmLeastResponseTime:
		i = t.least(c, true)
	case domain.AlgorithmIPHash:
		if !ip.IsValid() {
			return nil, ErrClientIP
		}
		i = ipHash(c, ip.Unmap())
	default:
		return nil, ErrAlgorithm
	}
	t.last = c[i].Server.ID
	return c[i].Server, nil
}

// Inherit continues a schedule only when the ordered tier, endpoints and
// weights are unchanged. Other algorithms start with fresh state.
func (s *Selector) Inherit(old *Selector, current, previous *plan.Pool) {
	if old == nil || s.algorithm != old.algorithm {
		return
	}
	if unchanged(current.Primary, previous.Primary) {
		s.primary = old.primary
	}
	if unchanged(current.Backup, previous.Backup) {
		s.backup = old.backup
	}
}

func unchanged(a, b []*plan.Server) bool {
	if len(a) != len(b) {
		return false
	}
	for i, v := range a {
		w := b[i]
		if v.ID != w.ID || v.Endpoint != w.Endpoint || v.Weight != w.Weight {
			return false
		}
	}
	return true
}
