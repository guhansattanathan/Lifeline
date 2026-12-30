package config_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func TestUnattachedPolicies(t *testing.T) {
	s := backendSnapshot()
	s.Pools = nil
	s.AffinityPolicies[0].Type = domain.AffinityCookie
	s.RateLimitPolicies[0].Scope = domain.RateLimitPerHeader
	s.RateLimitPolicies[0].HeaderName = "X-Client"
	s.HealthCheckPolicies[0].TLSEnabled = true
	if err := config.Validate(&s); err != nil {
		t.Fatalf("unattached policies with default probe TLS: %v", err)
	}
	s.HealthCheckPolicies[0].TLSPolicyID = &s.TLSPolicies[0].ID
	if err := config.Validate(&s); err != nil {
		t.Fatalf("custom probe TLS without server identity: %v", err)
	}
}

func TestInvalidUnattachedPolicies(t *testing.T) {
	for _, tc := range []struct {
		name, policy string
		edit         func(*config.Snapshot)
	}{
		{"invalid HTTP path", `health check policy "probe"`, func(s *config.Snapshot) { s.HealthCheckPolicies[0].Path = "relative" }},
		{"TLS reference without TLS", `health check policy "probe"`, func(s *config.Snapshot) { s.HealthCheckPolicies[0].TLSPolicyID = &s.TLSPolicies[0].ID }},
		{"disabled rate limit", `rate limit policy "limit"`, func(s *config.Snapshot) { s.RateLimitPolicies[0].IsEnabled = false; s.RateLimitPolicies[0].Limit = 0 }},
		{"missing header", `rate limit policy "limit"`, func(s *config.Snapshot) { s.RateLimitPolicies[0].Scope = domain.RateLimitPerHeader }},
		{"disabled affinity", `affinity policy "sticky"`, func(s *config.Snapshot) { s.AffinityPolicies[0].IsEnabled = false; s.AffinityPolicies[0].TTL = 0 }},
		{"invalid cookie", `affinity policy "sticky"`, func(s *config.Snapshot) {
			s.AffinityPolicies[0].Type = domain.AffinityCookie
			s.AffinityPolicies[0].CookieName = "bad name"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := backendSnapshot()
			s.Pools = nil
			tc.edit(&s)
			err := config.Validate(&s)
			if !errors.Is(err, config.ErrInvalidConfiguration) || !strings.Contains(err.Error(), tc.policy) {
				t.Fatalf("want invalid %s, got %v", tc.policy, err)
			}
		})
	}
}

func TestMissingProbeTLSPolicy(t *testing.T) {
	for _, name := range []string{"attached", "disabled and unattached"} {
		t.Run(name, func(t *testing.T) {
			s := backendSnapshot()
			p := &s.HealthCheckPolicies[0]
			if name == "disabled and unattached" {
				s.Pools = nil
				p.IsEnabled = false
			}
			missing := "unknown-tls"
			p.TLSEnabled, p.TLSPolicyID = true, &missing
			err := config.Validate(&s)
			if !errors.Is(err, config.ErrInvalidConfiguration) || !strings.Contains(err.Error(), p.ID) || !strings.Contains(err.Error(), missing) {
				t.Fatalf("want error identifying probe and missing TLS policy, got %v", err)
			}
		})
	}
}
