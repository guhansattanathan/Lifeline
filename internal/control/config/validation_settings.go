package config

import (
	"fmt"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

// Defaults are copied only at creation. Check protocol compatibility on the
// resource that actually uses the policy, after any explicit overrides.
func validateSettings(s domain.GlobalSettings, policies policyIndex) error {
	if err := s.Validate(); err != nil {
		return err
	}
	if id := s.DefaultHealthCheckPolicyID; id != nil && policies.checks[*id] == nil {
		return fmt.Errorf("default health check policy %q not found", *id)
	}
	if id := s.DefaultRateLimitPolicyID; id != nil && policies.limits[*id] == nil {
		return fmt.Errorf("default rate limit policy %q not found", *id)
	}
	if id := s.DefaultAffinityPolicyID; id != nil && policies.affinity[*id] == nil {
		return fmt.Errorf("default affinity policy %q not found", *id)
	}
	if id := s.DefaultTLSPolicyID; id != nil && policies.tls[*id] == nil {
		return fmt.Errorf("default TLS policy %q not found", *id)
	}
	return nil
}
