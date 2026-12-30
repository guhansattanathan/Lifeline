package config

import "fmt"

// Validate every policy, including disabled and unattached ones. Protocol
// compatibility with traffic is checked separately at each attachment.
func validatePolicies(cfg *Snapshot, policies policyIndex) error {
	for _, p := range cfg.HealthCheckPolicies {
		if err := p.Validate(); err != nil {
			return fmt.Errorf("health check policy %q: %w", p.ID, err)
		}
		if id := p.TLSPolicyID; id != nil && policies.tls[*id] == nil {
			return fmt.Errorf("health check policy %q: TLS policy %q not found", p.ID, *id)
		}
	}
	for _, p := range cfg.RateLimitPolicies {
		if err := p.Validate(); err != nil {
			return fmt.Errorf("rate limit policy %q: %w", p.ID, err)
		}
	}
	for _, p := range cfg.AffinityPolicies {
		if err := p.Validate(); err != nil {
			return fmt.Errorf("affinity policy %q: %w", p.ID, err)
		}
	}
	return nil
}
