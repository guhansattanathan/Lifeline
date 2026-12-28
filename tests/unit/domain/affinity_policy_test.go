package domain_test

import (
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func TestAffinityDefaults(t *testing.T) {
	p := domain.NewAffinityPolicy()
	if p.Type != domain.AffinitySourceIP || p.TTL != 30*time.Minute || !p.IsEnabled ||
		p.CookieName != "lifeline_session" || !p.CookieSecure || !p.CookieHTTPOnly || p.CookieSameSite != domain.SameSiteLax {
		t.Fatalf("unexpected defaults: %+v", p)
	}
}

func TestAffinityForPool(t *testing.T) {
	for _, tc := range []struct {
		kind     domain.AffinityType
		protocol domain.Protocol
		valid    bool
	}{
		{domain.AffinitySourceIP, domain.ProtocolTCP, true},
		{domain.AffinitySourceIP, domain.ProtocolHTTP, true},
		{domain.AffinityCookie, domain.ProtocolTCP, false},
		{domain.AffinityCookie, domain.ProtocolHTTP, true},
	} {
		p := domain.NewAffinityPolicy()
		p.Name, p.Type = "Sticky", tc.kind
		err := p.ValidateForPool(domain.BackendPool{Protocol: tc.protocol})
		if (err == nil) != tc.valid {
			t.Errorf("%s on %s: %v", tc.kind, tc.protocol, err)
		}
	}
}

func TestAffinityValidation(t *testing.T) {
	for name, change := range map[string]func(*domain.AffinityPolicy){
		"name":          func(p *domain.AffinityPolicy) { p.Name = " " },
		"type":          func(p *domain.AffinityPolicy) { p.Type = "ip_hash" },
		"ttl":           func(p *domain.AffinityPolicy) { p.TTL = 0 },
		"cookie":        func(p *domain.AffinityPolicy) { p.CookieName = "bad name" },
		"same site":     func(p *domain.AffinityPolicy) { p.CookieSameSite = "unknown" },
		"insecure none": func(p *domain.AffinityPolicy) { p.CookieSameSite = domain.SameSiteNone; p.CookieSecure = false },
	} {
		t.Run(name, func(t *testing.T) {
			p := domain.NewAffinityPolicy()
			p.Name, p.Type = "Web", domain.AffinityCookie
			change(&p)
			if p.Validate() == nil {
				t.Fatal("accepted invalid policy")
			}
		})
	}
}
