package domain_test

import (
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func TestGlobalSettingsSnapshot(t *testing.T) {
	s := domain.NewGlobalSettings()
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	if s.InstanceName != "Lifeline" || !s.MetricsEnabled || s.LogLevel != domain.LogInfo || s.GracefulShutdownTimeout != 30*time.Second {
		t.Fatal("unexpected instance defaults")
	}
	rate, health, affinity := "r1", "h1", "a1"
	s.DefaultRateLimitPolicyID = &rate
	s.DefaultHealthCheckPolicyID = &health
	s.DefaultAffinityPolicyID = &affinity
	s.DefaultMaxConnections = 40
	l := s.NewListener(domain.TLSDisabled)
	p := s.NewBackendPool(false)
	b := s.NewBackendServer("pool")
	s.DefaultAlgorithm = domain.AlgorithmLeastConnections
	s.DefaultMaxConnections = 90
	rate, health, affinity = "r2", "h2", "a2"
	if p.Algorithm != domain.AlgorithmRoundRobin || l.MaxConnections != 40 || p.MaxConnections != 40 || b.MaxConnections != 40 {
		t.Fatal("existing settings changed")
	}
	if *l.RateLimitPolicyID != "r1" || *p.RateLimitPolicyID != "r1" || *b.RateLimitPolicyID != "r1" || *p.HealthCheckPolicyID != "h1" || *p.AffinityPolicyID != "a1" {
		t.Fatal("existing references changed")
	}
	next := s.NewBackendPool(false)
	if next.Algorithm != domain.AlgorithmLeastConnections || next.MaxConnections != 90 || *next.RateLimitPolicyID != "r2" {
		t.Fatal("new pool missed updated settings")
	}
}

func TestConditionalTLSDefault(t *testing.T) {
	s := domain.NewGlobalSettings()
	id := "tls"
	s.DefaultTLSPolicyID = &id
	if s.NewListener(domain.TLSPassthrough).TLSPolicyID != nil || s.NewBackendPool(false).TLSPolicyID != nil || s.NewHealthCheckPolicy(domain.ProtocolHTTP, false).TLSPolicyID != nil {
		t.Fatal("unexpected TLS reference")
	}
	for _, ref := range []*string{s.NewListener(domain.TLSTermination).TLSPolicyID, s.NewBackendPool(true).TLSPolicyID, s.NewHealthCheckPolicy(domain.ProtocolHTTP, true).TLSPolicyID} {
		if ref == nil || ref == &id || *ref != id {
			t.Fatal("expected independent TLS ID")
		}
	}
}

func TestInvalidGlobalSettings(t *testing.T) {
	for name, change := range map[string]func(*domain.GlobalSettings){
		"name":      func(s *domain.GlobalSettings) { s.InstanceName = " " },
		"log":       func(s *domain.GlobalSettings) { s.LogLevel = "other" },
		"algorithm": func(s *domain.GlobalSettings) { s.DefaultAlgorithm = "other" },
		"timeout":   func(s *domain.GlobalSettings) { s.DefaultIdleTimeout = 0 },
		"address":   func(s *domain.GlobalSettings) { s.DefaultBindAddress = "bad" },
		"reference": func(s *domain.GlobalSettings) { s.DefaultAffinityPolicyID = new(string) },
	} {
		t.Run(name, func(t *testing.T) {
			s := domain.NewGlobalSettings()
			change(&s)
			if s.Validate() == nil {
				t.Fatal("invalid settings accepted")
			}
		})
	}
}
