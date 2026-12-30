package config_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func listenerSnapshot(protocol domain.Protocol) config.Snapshot {
	settings := domain.NewGlobalSettings()
	pool := settings.NewBackendPool(false)
	pool.ID, pool.Name, pool.Protocol = string(protocol)+"-pool", "Default", protocol
	l := domain.NewListener()
	l.ID, l.Name, l.Protocol = string(protocol)+"-listener", "Frontend", protocol
	l.Port, l.DefaultPoolID = 443, pool.ID
	return config.Snapshot{Settings: settings, Pools: []domain.BackendPool{pool}, Listeners: []domain.Listener{l}}
}

func TestListenerRelationships(t *testing.T) {
	for _, protocol := range []domain.Protocol{domain.ProtocolHTTP, domain.ProtocolTCP} {
		s := listenerSnapshot(protocol)
		if err := config.Validate(&s); err != nil {
			t.Fatal(err)
		}
		if protocol == domain.ProtocolTCP {
			s.Listeners[0].TLSMode = domain.TLSPassthrough
			if err := config.Validate(&s); err != nil {
				t.Fatal(err)
			}
		}
	}

	s := listenerSnapshot(domain.ProtocolHTTP)
	tls := domain.NewTLSPolicy()
	tls.ID, tls.Name, tls.CertificateIDs = "tls", "Frontend TLS", []string{"cert"}
	s.Certificates = []domain.Certificate{testCertificate(t, "cert", false, nil)}
	s.TLSPolicies = []domain.TLSPolicy{tls}
	routes := domain.NewRoutingPolicy()
	routes.ID, routes.Name = "routes", "Web"
	s.RoutingPolicies = []domain.RoutingPolicy{routes}
	rate := domain.NewRateLimitPolicy()
	rate.ID, rate.Name = "rate", "Requests"
	rate.Scope, rate.HeaderName = domain.RateLimitPerHeader, "X-Client"
	s.RateLimitPolicies = []domain.RateLimitPolicy{rate}
	l := &s.Listeners[0]
	l.TLSMode, l.TLSPolicyID = domain.TLSTermination, &tls.ID
	l.RoutingPolicyID, l.RateLimitPolicyID = &routes.ID, &rate.ID
	shared := *l
	shared.ID, shared.Port = "second", 8443
	s.Listeners = append(s.Listeners, shared)
	if err := config.Validate(&s); err != nil {
		t.Fatal(err)
	}
	s.RoutingPolicies[0].IsEnabled = false
	s.RateLimitPolicies[0].IsEnabled = false
	if err := config.Validate(&s); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidListenerRelationships(t *testing.T) {
	id := "policy"
	for _, tc := range []struct {
		name     string
		protocol domain.Protocol
		change   func(*domain.Listener, *config.Snapshot)
		want     string
	}{
		{"no default pool", "http", func(l *domain.Listener, s *config.Snapshot) { l.DefaultPoolID = "" }, "default pool"},
		{"disabled missing pool", "http", func(l *domain.Listener, s *config.Snapshot) { l.IsEnabled = false; s.Pools = nil }, "default pool"},
		{"protocol mismatch", "tcp", func(l *domain.Listener, s *config.Snapshot) { s.Pools[0].Protocol = domain.ProtocolHTTP }, "incompatible"},
		{"HTTP passthrough", "http", func(l *domain.Listener, s *config.Snapshot) { l.TLSMode = domain.TLSPassthrough }, "incompatible"},
		{"double TLS", "tcp", func(l *domain.Listener, s *config.Snapshot) {
			l.TLSMode = domain.TLSPassthrough
			s.Pools[0].TLSEnabled = true
		}, "incompatible"},
		{"missing routing policy", "http", func(l *domain.Listener, s *config.Snapshot) { l.RoutingPolicyID = &id }, "routing policy"},
		{"TCP routing", "tcp", func(l *domain.Listener, s *config.Snapshot) {
			l.RoutingPolicyID = &id
			s.RoutingPolicies = []domain.RoutingPolicy{{ID: id}}
		}, "HTTP listener"},
		{"termination without policy", "http", func(l *domain.Listener, s *config.Snapshot) { l.TLSMode = domain.TLSTermination }, "requires a TLS policy"},
		{"unknown TLS policy", "tcp", func(l *domain.Listener, s *config.Snapshot) { l.TLSMode = domain.TLSTermination; l.TLSPolicyID = &id }, "not found"},
		{"no identity", "http", func(l *domain.Listener, s *config.Snapshot) {
			l.TLSMode, l.TLSPolicyID = domain.TLSTermination, &id
			p := domain.NewTLSPolicy()
			p.ID, p.Name = id, "Outbound"
			s.TLSPolicies = []domain.TLSPolicy{p}
		}, "certificate"},
		{"TLS disabled with policy", "http", func(l *domain.Listener, s *config.Snapshot) { l.TLSPolicyID = &id }, "requires TLS termination"},
		{"passthrough with policy", "tcp", func(l *domain.Listener, s *config.Snapshot) { l.TLSMode = domain.TLSPassthrough; l.TLSPolicyID = &id }, "requires TLS termination"},
		{"missing rate limit", "tcp", func(l *domain.Listener, s *config.Snapshot) { l.RateLimitPolicyID = &id }, "rate limit policy"},
		{"TCP header limit", "tcp", func(l *domain.Listener, s *config.Snapshot) {
			l.RateLimitPolicyID = &id
			p := domain.NewRateLimitPolicy()
			p.ID, p.Name, p.Scope, p.HeaderName = id, "Limit", domain.RateLimitPerHeader, "X-Client"
			s.RateLimitPolicies = []domain.RateLimitPolicy{p}
		}, "requires HTTP"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := listenerSnapshot(tc.protocol)
			tc.change(&s.Listeners[0], &s)
			err := config.Validate(&s)
			if !errors.Is(err, config.ErrInvalidConfiguration) || !strings.Contains(err.Error(), s.Listeners[0].ID) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want invalid configuration naming listener and containing %q", err, tc.want)
			}
		})
	}
}
