package config_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func routingSnapshot() config.Snapshot {
	s := listenerSnapshot(domain.ProtocolHTTP)
	target := s.Settings.NewBackendPool(true)
	target.ID, target.Name, target.Protocol = "api", "API", domain.ProtocolHTTP
	s.Pools = append(s.Pools, target)
	p := domain.NewRoutingPolicy()
	p.ID, p.Name = "routes", "Web"
	r := domain.NewRoutingRule(p.ID)
	r.ID, r.Name, r.Path, r.TargetPoolID = "orders", "Orders", "/orders", target.ID
	p.Rules = []domain.RoutingRule{r}
	s.RoutingPolicies = []domain.RoutingPolicy{p}
	s.Listeners[0].RoutingPolicyID = &p.ID
	return s
}

func TestRoutingSharedPolicy(t *testing.T) {
	s := routingSnapshot()
	other := s.Listeners[0]
	other.ID, other.Port, other.DefaultPoolID = "second", 8443, "api"
	s.Listeners = append(s.Listeners, other)
	if err := config.Validate(&s); err != nil {
		t.Fatal(err)
	}
	s.Listeners = nil
	if err := config.Validate(&s); err != nil {
		t.Fatalf("unattached policy: %v", err)
	}
}

func TestInvalidRoutingTargets(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*config.Snapshot)
		want string
	}{
		{"missing pool", func(s *config.Snapshot) { s.Pools = s.Pools[:1] }, "not found"},
		{"TCP target", func(s *config.Snapshot) { s.Pools[1].Protocol = domain.ProtocolTCP }, "must use HTTP"},
		{"unattached policy", func(s *config.Snapshot) { s.Listeners = nil; s.Pools = nil }, "not found"},
		{"disabled policy", func(s *config.Snapshot) { s.RoutingPolicies[0].IsEnabled = false; s.Pools = s.Pools[:1] }, "not found"},
		{"disabled rule", func(s *config.Snapshot) {
			s.RoutingPolicies[0].Rules[0].IsEnabled = false
			s.Pools[1].Protocol = domain.ProtocolTCP
		}, "must use HTTP"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := routingSnapshot()
			tc.edit(&s)
			err := config.Validate(&s)
			if !errors.Is(err, config.ErrInvalidConfiguration) {
				t.Fatalf("expected invalid configuration, got %v", err)
			}
			for _, part := range []string{"routes", "orders", "api", tc.want} {
				if !strings.Contains(err.Error(), part) {
					t.Fatalf("error %q missing %q", err, part)
				}
			}
		})
	}
}

func TestRoutingPolicyDomainValidation(t *testing.T) {
	for name, edit := range map[string]func(*domain.RoutingPolicy){
		"wrong parent":  func(p *domain.RoutingPolicy) { p.Rules[0].PolicyID = "other" },
		"empty target":  func(p *domain.RoutingPolicy) { p.Rules[0].TargetPoolID = "" },
		"no conditions": func(p *domain.RoutingPolicy) { p.Rules[0].Path = "" },
		"duplicate priority": func(p *domain.RoutingPolicy) {
			next := p.Rules[0]
			next.ID, next.Path = "users", "/users"
			p.Rules = append(p.Rules, next)
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := routingSnapshot()
			edit(&s.RoutingPolicies[0])
			if err := config.Validate(&s); !errors.Is(err, config.ErrInvalidConfiguration) || !strings.Contains(err.Error(), "routes") {
				t.Fatalf("expected invalid routing policy, got %v", err)
			}
		})
	}
}
