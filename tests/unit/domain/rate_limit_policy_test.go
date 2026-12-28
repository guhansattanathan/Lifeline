package domain_test

import (
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func TestRateLimitDefaults(t *testing.T) {
	p := domain.NewRateLimitPolicy()
	if p.Algorithm != domain.RateLimitTokenBucket || p.Scope != domain.RateLimitGlobal || p.Limit != 100 || p.Interval != time.Second || p.Burst != 0 || !p.IsEnabled {
		t.Fatalf("unexpected defaults: %+v", p)
	}
	p.Limit = 1<<32 - 1
	p.Burst = 1
	if p.Capacity() != 1<<32 {
		t.Fatal("capacity overflow")
	}
	if domain.NewListener().RateLimitPolicyID != nil || domain.NewBackendPool().RateLimitPolicyID != nil || domain.NewBackendServer("pool").RateLimitPolicyID != nil {
		t.Fatal("limits must be opt-in")
	}
}

func TestRateLimitScopes(t *testing.T) {
	p := domain.NewRateLimitPolicy()
	p.Name = "Traffic"
	for _, scope := range []domain.RateLimitScope{domain.RateLimitGlobal, domain.RateLimitPerIP, domain.RateLimitPerHeader} {
		p.Scope = scope
		if scope == domain.RateLimitPerHeader {
			p.HeaderName = "X-Client-ID"
		}
		if err := p.ValidateForProtocol(domain.ProtocolHTTP); err != nil {
			t.Fatal(err)
		}
		if err := p.ValidateForProtocol(domain.ProtocolTCP); (err != nil) != (scope == domain.RateLimitPerHeader) {
			t.Errorf("TCP %s: %v", scope, err)
		}
	}
}

func TestInvalidRateLimit(t *testing.T) {
	for name, change := range map[string]func(*domain.RateLimitPolicy){
		"name":           func(p *domain.RateLimitPolicy) { p.Name = " " },
		"limit":          func(p *domain.RateLimitPolicy) { p.Limit = 0 },
		"interval":       func(p *domain.RateLimitPolicy) { p.Interval = -1 },
		"algorithm":      func(p *domain.RateLimitPolicy) { p.Algorithm = "unknown" },
		"scope":          func(p *domain.RateLimitPolicy) { p.Scope = "unknown" },
		"missing header": func(p *domain.RateLimitPolicy) { p.Scope = domain.RateLimitPerHeader },
		"invalid header": func(p *domain.RateLimitPolicy) { p.Scope = domain.RateLimitPerHeader; p.HeaderName = "Not Valid" },
		"unused header":  func(p *domain.RateLimitPolicy) { p.HeaderName = "X-ID" },
	} {
		t.Run(name, func(t *testing.T) {
			p := domain.NewRateLimitPolicy()
			p.Name = "Traffic"
			change(&p)
			if p.Validate() == nil {
				t.Fatal("accepted invalid policy")
			}
		})
	}
}
