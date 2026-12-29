package config

import (
	"fmt"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

// Disabled listeners release their bindings but still need valid references.
func validateListeners(cfg *Snapshot) error {
	if len(cfg.Listeners) == 0 {
		return nil
	}
	pools := make(map[string]*domain.BackendPool, len(cfg.Pools))
	for i := range cfg.Pools {
		p := &cfg.Pools[i]
		pools[p.ID] = p
	}
	tls := make(map[string]*domain.TLSPolicy, len(cfg.TLSPolicies))
	for i := range cfg.TLSPolicies {
		p := &cfg.TLSPolicies[i]
		tls[p.ID] = p
	}
	routes := make(map[string]bool, len(cfg.RoutingPolicies))
	for i := range cfg.RoutingPolicies {
		routes[cfg.RoutingPolicies[i].ID] = true
	}
	limits := make(map[string]*domain.RateLimitPolicy, len(cfg.RateLimitPolicies))
	for i := range cfg.RateLimitPolicies {
		p := &cfg.RateLimitPolicies[i]
		limits[p.ID] = p
	}

	for _, l := range cfg.Listeners {
		pool := pools[l.DefaultPoolID]
		if pool == nil {
			return fmt.Errorf("listener %q: default pool %q not found", l.ID, l.DefaultPoolID)
		}
		if !pool.CompatibleWith(l) {
			return fmt.Errorf("listener %q: protocol %q and TLS mode %q incompatible with default pool %q (protocol %q, TLS enabled %t)", l.ID, l.Protocol, l.TLSMode, pool.ID, pool.Protocol, pool.TLSEnabled)
		}
		if err := l.ValidateRouting(); err != nil {
			return fmt.Errorf("listener %q: %w", l.ID, err)
		}
		if id := l.RoutingPolicyID; id != nil && !routes[*id] {
			return fmt.Errorf("listener %q: routing policy %q not found", l.ID, *id)
		}
		if l.TLSMode == domain.TLSTermination {
			if l.TLSPolicyID == nil {
				return fmt.Errorf("listener %q: TLS termination requires a TLS policy", l.ID)
			}
			p := tls[*l.TLSPolicyID]
			if p == nil {
				return fmt.Errorf("listener %q: TLS policy %q not found", l.ID, *l.TLSPolicyID)
			}
			if err := p.ValidateForTermination(); err != nil {
				return fmt.Errorf("listener %q: TLS policy %q: %w", l.ID, p.ID, err)
			}
		} else if l.TLSPolicyID != nil {
			return fmt.Errorf("listener %q: TLS policy %q requires TLS termination", l.ID, *l.TLSPolicyID)
		}
		if id := l.RateLimitPolicyID; id != nil {
			p := limits[*id]
			if p == nil {
				return fmt.Errorf("listener %q: rate limit policy %q not found", l.ID, *id)
			}
			if err := p.ValidateForProtocol(l.Protocol); err != nil {
				return fmt.Errorf("listener %q: rate limit policy %q: %w", l.ID, p.ID, err)
			}
		}
	}
	return nil
}
