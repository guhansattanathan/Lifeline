package config_test

import (
	"context"
	"errors"
	"testing"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func TestValidateResourceIDs(t *testing.T) {
	for name, cfg := range map[string]*config.Snapshot{
		"nil":               nil,
		"blank":             {Listeners: []domain.Listener{{ID: "  "}}},
		"missing server ID": {Pools: []domain.BackendPool{{ID: "pool", Servers: []domain.BackendServer{{}}}}},
	} {
		if err := config.Validate(cfg); !errors.Is(err, config.ErrInvalidConfiguration) {
			t.Errorf("%s: got %v, want invalid configuration", name, err)
		}
	}
	for name, cfg := range map[string]config.Snapshot{
		"certificate":         {Certificates: []domain.Certificate{{ID: "same"}, {ID: "same"}}},
		"TLS policy":          {TLSPolicies: []domain.TLSPolicy{{ID: "same"}, {ID: "same"}}},
		"health check policy": {HealthCheckPolicies: []domain.HealthCheckPolicy{{ID: "same"}, {ID: "same"}}},
		"rate limit policy":   {RateLimitPolicies: []domain.RateLimitPolicy{{ID: "same"}, {ID: "same"}}},
		"affinity policy":     {AffinityPolicies: []domain.AffinityPolicy{{ID: "same"}, {ID: "same"}}},
		"backend pool":        {Pools: []domain.BackendPool{{ID: "same"}, {ID: "same"}}},
		"routing policy":      {RoutingPolicies: []domain.RoutingPolicy{{ID: "same"}, {ID: "same"}}},
		"listener":            {Listeners: []domain.Listener{{ID: "same"}, {ID: "same"}}},
		"servers across pools": {Pools: []domain.BackendPool{
			{ID: "a", Servers: []domain.BackendServer{{ID: "same"}}},
			{ID: "b", Servers: []domain.BackendServer{{ID: "same"}}},
		}},
		"rules across policies": {RoutingPolicies: []domain.RoutingPolicy{
			{ID: "a", Rules: []domain.RoutingRule{{ID: "same"}}},
			{ID: "b", Rules: []domain.RoutingRule{{ID: "same"}}},
		}},
	} {
		if err := config.Validate(&cfg); !errors.Is(err, config.ErrDuplicateID) || !errors.Is(err, config.ErrInvalidConfiguration) {
			t.Errorf("%s: got %v, want duplicate ID", name, err)
		}
	}
	cfg := listenerSnapshot(domain.ProtocolHTTP)
	cfg.Listeners[0].ID = cfg.Pools[0].ID
	if err := config.Validate(&cfg); err != nil {
		t.Errorf("shared ID across types: %v", err)
	}
}

func TestValidateBindings(t *testing.T) {
	for _, tc := range []struct {
		name, a, b string
		port       uint16
		disabled   bool
		want       error
	}{
		{"identical", "127.0.0.1", "127.0.0.1", 443, false, config.ErrBindingConflict},
		{"different ports", "*", "*", 8443, false, nil},
		{"different addresses", "127.0.0.1", "127.0.0.2", 443, false, nil},
		{"disabled", "*", "*", 443, true, nil},
		{"v4 wildcard", "0.0.0.0", "127.0.0.1", 443, false, config.ErrBindingConflict},
		{"v6 wildcard", "::1", "::", 443, false, config.ErrBindingConflict},
		{"separate families", "0.0.0.0", "::", 443, false, nil},
		{"dual v4", "*", "0.0.0.0", 443, false, config.ErrBindingConflict},
		{"dual v6", "::1", "*", 443, false, config.ErrBindingConflict},
		{"equivalent IPv6", "2001:db8::1", "2001:0db8::1", 443, false, config.ErrBindingConflict},
		{"mapped IPv4", "::ffff:127.0.0.1", "127.0.0.1", 443, false, config.ErrBindingConflict},
		{"invalid address", "::", "localhost", 443, false, config.ErrInvalidConfiguration},
		{"zero port", "::", "::1", 0, false, config.ErrInvalidConfiguration},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := listenerSnapshot(domain.ProtocolHTTP)
			tcp := listenerSnapshot(domain.ProtocolTCP)
			cfg.Listeners[0].BindAddress = tc.a
			b := tcp.Listeners[0]
			b.BindAddress, b.Port, b.IsEnabled = tc.b, tc.port, !tc.disabled
			cfg.Listeners = append(cfg.Listeners, b)
			cfg.Pools = append(cfg.Pools, tcp.Pools[0])
			if err := config.Validate(&cfg); !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestManagerRejectsInvalidReload(t *testing.T) {
	invalid := false
	m := config.NewManager(loadFunc(func(context.Context) (config.Snapshot, error) {
		s := listenerSnapshot(domain.ProtocolHTTP)
		s.Listeners[0].ID = "original"
		if invalid {
			s.Listeners = append(s.Listeners, s.Listeners[0])
		}
		return s, nil
	}))
	if err := m.Load(t.Context()); err != nil {
		t.Fatal(err)
	}
	invalid = true
	if err := m.Load(t.Context()); !errors.Is(err, config.ErrDuplicateID) {
		t.Fatalf("got %v, want duplicate ID", err)
	}
	s, err := m.Snapshot()
	if err != nil || len(s.Listeners) != 1 || s.Listeners[0].ID != "original" {
		t.Fatalf("previous snapshot lost: %v", err)
	}
}
