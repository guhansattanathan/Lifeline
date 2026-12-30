package config

import (
	"fmt"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

// Routing policies are HTTP-only, even before a listener references them.
// Disabling a policy or rule skips evaluation but preserves its dependencies.
func validateRouting(policies []domain.RoutingPolicy, pools map[string]*domain.BackendPool) error {
	for _, policy := range policies {
		if err := policy.Validate(); err != nil {
			return fmt.Errorf("routing policy %q: %w", policy.ID, err)
		}
		for _, rule := range policy.Rules {
			pool := pools[rule.TargetPoolID]
			if pool == nil {
				return fmt.Errorf("routing policy %q: rule %q: target pool %q not found", policy.ID, rule.ID, rule.TargetPoolID)
			}
			if pool.Protocol != domain.ProtocolHTTP {
				return fmt.Errorf("routing policy %q: rule %q: target pool %q must use HTTP, got %q", policy.ID, rule.ID, pool.ID, pool.Protocol)
			}
		}
	}
	return nil
}
