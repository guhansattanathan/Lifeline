package config_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func backendSnapshot() config.Snapshot {
	check := domain.NewHealthCheckPolicy(domain.ProtocolHTTP)
	check.ID, check.Name = "probe", "Readiness"
	affinity := domain.NewAffinityPolicy()
	affinity.ID, affinity.Name = "sticky", "Affinity"
	limit := domain.NewRateLimitPolicy()
	limit.ID, limit.Name = "limit", "Rate"
	tls := domain.NewTLSPolicy()
	tls.ID, tls.Name = "tls", "Outbound"
	pool := domain.NewBackendPool()
	pool.ID, pool.Name, pool.Protocol = "db", "Database", domain.ProtocolTCP
	pool.HealthCheckPolicyID, pool.AffinityPolicyID = &check.ID, &affinity.ID
	pool.TLSEnabled, pool.TLSPolicyID = true, &tls.ID
	pool.RateLimitPolicyID = &limit.ID
	server := domain.NewBackendServer(pool.ID)
	server.ID, server.Name, server.Address, server.Port = "primary", "Primary", "db.internal", 5432
	server.RateLimitPolicyID = &limit.ID
	pool.Servers = []domain.BackendServer{server}
	return config.Snapshot{
		Settings:            domain.NewGlobalSettings(),
		Pools:               []domain.BackendPool{pool},
		TLSPolicies:         []domain.TLSPolicy{tls},
		HealthCheckPolicies: []domain.HealthCheckPolicy{check},
		AffinityPolicies:    []domain.AffinityPolicy{affinity},
		RateLimitPolicies:   []domain.RateLimitPolicy{limit},
	}
}

func TestBackendRelationships(t *testing.T) {
	s := backendSnapshot()
	if err := config.Validate(&s); err != nil {
		t.Fatal(err)
	}
	// Separate memberships can share an endpoint and policies across pools.
	web := s.Clone().Pools[0]
	web.ID, web.Protocol = "web", domain.ProtocolHTTP
	web.Servers[0].ID, web.Servers[0].PoolID = "backup", web.ID
	web.Servers[0].IsBackup = true
	s.Pools = append(s.Pools, web)
	if err := config.Validate(&s); err != nil {
		t.Fatal(err)
	}
	s.Pools = s.Pools[1:]
	s.AffinityPolicies[0].Type = domain.AffinityCookie
	s.RateLimitPolicies[0].Scope = domain.RateLimitPerHeader
	s.RateLimitPolicies[0].HeaderName = "X-Client"
	if err := config.Validate(&s); err != nil {
		t.Fatal(err)
	}
	s.Pools[0].Servers = nil
	s.Pools[0].TLSPolicyID = nil
	if err := config.Validate(&s); err != nil {
		t.Fatalf("empty pool with default outbound TLS: %v", err)
	}
}

func TestInvalidBackendRelationships(t *testing.T) {
	missing := "missing"
	for _, tc := range []struct {
		name string
		edit func(*config.Snapshot)
		want string
	}{
		{"protocol", func(s *config.Snapshot) { s.Pools[0].Protocol = "udp" }, "unsupported protocol"},
		{"missing health check", func(s *config.Snapshot) { s.HealthCheckPolicies = nil }, "health check policy"},
		{"invalid health check", func(s *config.Snapshot) { s.HealthCheckPolicies[0].HealthyThreshold = 0 }, "health check policy"},
		{"missing affinity", func(s *config.Snapshot) { s.AffinityPolicies = nil }, "affinity policy"},
		{"TCP cookie", func(s *config.Snapshot) { s.AffinityPolicies[0].Type = domain.AffinityCookie }, "incompatible"},
		{"missing TLS", func(s *config.Snapshot) { s.TLSPolicies = nil }, "TLS policy"},
		{"TLS off", func(s *config.Snapshot) { s.Pools[0].TLSEnabled = false }, "requires backend TLS"},
		{"invalid outbound TLS", func(s *config.Snapshot) { s.TLSPolicies[0].MaxVersion = 0 }, "TLS policy"},
		{"missing pool limit", func(s *config.Snapshot) { s.Pools[0].RateLimitPolicyID = &missing }, "rate limit policy"},
		{"missing server limit", func(s *config.Snapshot) { s.Pools[0].Servers[0].RateLimitPolicyID = &missing }, "server \"primary\": rate limit policy"},
		{"missing parent", func(s *config.Snapshot) { s.Pools[0].Servers[0].PoolID = "" }, "references pool"},
		{"disabled wrong parent", func(s *config.Snapshot) {
			s.Pools[0].IsEnabled = false
			s.Pools[0].Servers[0].IsEnabled = false
			s.Pools[0].Servers[0].PoolID = "other"
		}, "references pool"},
		{"TCP pool header limit", func(s *config.Snapshot) {
			s.RateLimitPolicies[0].Scope = domain.RateLimitPerHeader
			s.RateLimitPolicies[0].HeaderName = "X-Client"
		}, "requires HTTP"},
		{"TCP server header limit", func(s *config.Snapshot) {
			s.Pools[0].RateLimitPolicyID = nil
			s.RateLimitPolicies[0].Scope = domain.RateLimitPerHeader
			s.RateLimitPolicies[0].HeaderName = "X-Client"
		}, "server \"primary\": rate limit policy"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := backendSnapshot()
			tc.edit(&s)
			err := config.Validate(&s)
			if !errors.Is(err, config.ErrInvalidConfiguration) || !strings.Contains(err.Error(), "pool \"db\"") || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want invalid pool db with %q", err, tc.want)
			}
		})
	}
}
