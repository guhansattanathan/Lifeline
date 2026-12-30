package config_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func TestSettingsDefaults(t *testing.T) {
	s := config.Snapshot{Settings: domain.NewGlobalSettings()}
	if err := config.Validate(&s); err != nil {
		t.Fatalf("built-in defaults: %v", err)
	}

	s = backendSnapshot()
	s.Settings.DefaultHealthCheckPolicyID = &s.HealthCheckPolicies[0].ID
	s.Settings.DefaultRateLimitPolicyID = &s.RateLimitPolicies[0].ID
	s.Settings.DefaultAffinityPolicyID = &s.AffinityPolicies[0].ID
	s.Settings.DefaultTLSPolicyID = &s.TLSPolicies[0].ID
	// The HTTP-only defaults must not be applied to the existing TCP pool.
	s.AffinityPolicies[0].Type = domain.AffinityCookie
	s.RateLimitPolicies[0].Scope = domain.RateLimitPerHeader
	s.RateLimitPolicies[0].HeaderName = "X-Client"
	pool := &s.Pools[0]
	pool.AffinityPolicyID, pool.RateLimitPolicyID, pool.HealthCheckPolicyID = nil, nil, nil
	pool.Servers[0].RateLimitPolicyID = nil
	pool.TLSEnabled, pool.TLSPolicyID = false, nil
	before := s.Clone()
	if err := config.Validate(&s); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(&s, before) {
		t.Fatal("validation changed existing configuration")
	}
}

func TestInvalidSettings(t *testing.T) {
	blank := " "
	for name, edit := range map[string]func(*domain.GlobalSettings){
		"instance name":    func(s *domain.GlobalSettings) { s.InstanceName = " " },
		"log level":        func(s *domain.GlobalSettings) { s.LogLevel = "unknown" },
		"algorithm":        func(s *domain.GlobalSettings) { s.DefaultAlgorithm = "unknown" },
		"shutdown timeout": func(s *domain.GlobalSettings) { s.GracefulShutdownTimeout = 0 },
		"connect timeout":  func(s *domain.GlobalSettings) { s.DefaultConnectTimeout = -1 },
		"response timeout": func(s *domain.GlobalSettings) { s.DefaultResponseTimeout = 0 },
		"idle timeout":     func(s *domain.GlobalSettings) { s.DefaultIdleTimeout = 0 },
		"bind address":     func(s *domain.GlobalSettings) { s.DefaultBindAddress = "invalid" },
		"blank policy":     func(s *domain.GlobalSettings) { s.DefaultTLSPolicyID = &blank },
	} {
		t.Run(name, func(t *testing.T) {
			s := config.Snapshot{Settings: domain.NewGlobalSettings()}
			edit(&s.Settings)
			err := config.Validate(&s)
			if !errors.Is(err, config.ErrInvalidConfiguration) || !strings.Contains(err.Error(), "global settings") {
				t.Fatalf("expected invalid global settings, got %v", err)
			}
		})
	}
}

func TestDefaultPolicyReferences(t *testing.T) {
	for _, tc := range []struct {
		kind    string
		field   func(*domain.GlobalSettings) **string
		wrongID string
	}{
		{"health check", func(s *domain.GlobalSettings) **string { return &s.DefaultHealthCheckPolicyID }, "limit"},
		{"rate limit", func(s *domain.GlobalSettings) **string { return &s.DefaultRateLimitPolicyID }, "sticky"},
		{"affinity", func(s *domain.GlobalSettings) **string { return &s.DefaultAffinityPolicyID }, "tls"},
		{"TLS", func(s *domain.GlobalSettings) **string { return &s.DefaultTLSPolicyID }, "probe"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			s := backendSnapshot()
			s.Pools = nil
			for _, id := range []string{"missing", tc.wrongID} {
				*tc.field(&s.Settings) = &id
				err := config.Validate(&s)
				if !errors.Is(err, config.ErrInvalidConfiguration) || !strings.Contains(err.Error(), "default "+tc.kind+" policy") || !strings.Contains(err.Error(), id) {
					t.Fatalf("expected invalid default %s policy %q, got %v", tc.kind, id, err)
				}
			}
		})
	}
}
