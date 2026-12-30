package config

import (
	"maps"
	"slices"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

// Snapshot contains the complete persisted configuration of one LifelineLB instance.
type Snapshot struct {
	Settings            domain.GlobalSettings
	Certificates        []domain.Certificate
	TLSPolicies         []domain.TLSPolicy
	HealthCheckPolicies []domain.HealthCheckPolicy
	RateLimitPolicies   []domain.RateLimitPolicy
	AffinityPolicies    []domain.AffinityPolicy
	Pools               []domain.BackendPool
	RoutingPolicies     []domain.RoutingPolicy
	Listeners           []domain.Listener
}

// Clone returns an independently editable copy, preserving nil fields.
func (s *Snapshot) Clone() *Snapshot {
	if s == nil {
		return nil
	}
	c := *s
	g := &c.Settings
	g.DefaultHealthCheckPolicyID = clonePtr(g.DefaultHealthCheckPolicyID)
	g.DefaultRateLimitPolicyID = clonePtr(g.DefaultRateLimitPolicyID)
	g.DefaultAffinityPolicyID = clonePtr(g.DefaultAffinityPolicyID)
	g.DefaultTLSPolicyID = clonePtr(g.DefaultTLSPolicyID)

	c.Certificates = slices.Clone(s.Certificates)
	for i := range c.Certificates {
		c.Certificates[i].SealedKey = slices.Clone(s.Certificates[i].SealedKey)
		c.Certificates[i].Domains = slices.Clone(s.Certificates[i].Domains)
	}
	c.TLSPolicies = slices.Clone(s.TLSPolicies)
	for i := range c.TLSPolicies {
		p := &c.TLSPolicies[i]
		p.CertificateIDs = slices.Clone(p.CertificateIDs)
		p.TrustedCAIDs = slices.Clone(p.TrustedCAIDs)
		p.CipherSuites = slices.Clone(p.CipherSuites)
	}
	c.HealthCheckPolicies = slices.Clone(s.HealthCheckPolicies)
	for i := range c.HealthCheckPolicies {
		p := &c.HealthCheckPolicies[i]
		p.TLSPolicyID = clonePtr(p.TLSPolicyID)
		p.Port = clonePtr(p.Port)
		p.ExpectedStatusCodes = slices.Clone(p.ExpectedStatusCodes)
	}
	c.RateLimitPolicies = slices.Clone(s.RateLimitPolicies)
	c.AffinityPolicies = slices.Clone(s.AffinityPolicies)

	c.Pools = slices.Clone(s.Pools)
	for i := range c.Pools {
		p := &c.Pools[i]
		p.HealthCheckPolicyID = clonePtr(p.HealthCheckPolicyID)
		p.AffinityPolicyID = clonePtr(p.AffinityPolicyID)
		p.RateLimitPolicyID = clonePtr(p.RateLimitPolicyID)
		p.TLSPolicyID = clonePtr(p.TLSPolicyID)
		p.Servers = slices.Clone(p.Servers)
		for j := range p.Servers {
			server := &p.Servers[j]
			server.RateLimitPolicyID = clonePtr(server.RateLimitPolicyID)
		}
	}

	c.RoutingPolicies = slices.Clone(s.RoutingPolicies)
	for i := range c.RoutingPolicies {
		p := &c.RoutingPolicies[i]
		p.Rules = slices.Clone(p.Rules)
		for j := range p.Rules {
			rule := &p.Rules[j]
			rule.Headers = maps.Clone(rule.Headers)
		}
	}
	c.Listeners = slices.Clone(s.Listeners)
	for i := range c.Listeners {
		l := &c.Listeners[i]
		l.TLSPolicyID = clonePtr(l.TLSPolicyID)
		l.RoutingPolicyID = clonePtr(l.RoutingPolicyID)
		l.RateLimitPolicyID = clonePtr(l.RateLimitPolicyID)
	}
	return &c
}

func clonePtr[T any](v *T) *T {
	if v == nil {
		return nil
	}
	value := *v
	return &value
}
