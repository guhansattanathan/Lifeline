package config

import (
	"fmt"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

// Pool membership and policy references apply even to disabled resources.
func validateBackendPools(cfg *Snapshot, policies policyIndex) error {
	for i := range cfg.Pools {
		pool := &cfg.Pools[i]
		if pool.Protocol != domain.ProtocolTCP && pool.Protocol != domain.ProtocolHTTP {
			return fmt.Errorf("pool %q: unsupported protocol %q", pool.ID, pool.Protocol)
		}
		if id := pool.HealthCheckPolicyID; id != nil {
			p := policies.checks[*id]
			if p == nil {
				return fmt.Errorf("pool %q: health check policy %q not found", pool.ID, *id)
			}
			// A probe may use a different protocol from the traffic it monitors.
			if err := p.Validate(); err != nil {
				return fmt.Errorf("pool %q: health check policy %q: %w", pool.ID, p.ID, err)
			}
		}
		if id := pool.AffinityPolicyID; id != nil {
			p := policies.affinity[*id]
			if p == nil {
				return fmt.Errorf("pool %q: affinity policy %q not found", pool.ID, *id)
			}
			if err := p.ValidateForPool(*pool); err != nil {
				return fmt.Errorf("pool %q: affinity policy %q: %w", pool.ID, p.ID, err)
			}
		}
		if id := pool.TLSPolicyID; id != nil {
			if !pool.TLSEnabled {
				return fmt.Errorf("pool %q: TLS policy %q requires backend TLS", pool.ID, *id)
			}
			p := policies.tls[*id]
			if p == nil {
				return fmt.Errorf("pool %q: TLS policy %q not found", pool.ID, *id)
			}
			if err := p.Validate(); err != nil {
				return fmt.Errorf("pool %q: TLS policy %q: %w", pool.ID, p.ID, err)
			}
		}
		if err := policies.validateRateLimit(pool.RateLimitPolicyID, pool.Protocol); err != nil {
			return fmt.Errorf("pool %q: %w", pool.ID, err)
		}
		for _, server := range pool.Servers {
			if server.PoolID != pool.ID {
				return fmt.Errorf("pool %q: server %q references pool %q", pool.ID, server.ID, server.PoolID)
			}
			if err := policies.validateRateLimit(server.RateLimitPolicyID, pool.Protocol); err != nil {
				return fmt.Errorf("pool %q: server %q: %w", pool.ID, server.ID, err)
			}
		}
	}
	return nil
}
