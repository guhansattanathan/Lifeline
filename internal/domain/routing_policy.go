package domain

import (
	"fmt"
	"strings"
	"time"
)

type PathMatchType string

const (
	PathExact  PathMatchType = "exact"
	PathPrefix PathMatchType = "prefix"
)

// RoutingPolicy is a reusable set of HTTP rules. Each listener owns its fallback.
type RoutingPolicy struct {
	ID          string
	Name        string
	Description string
	Rules       []RoutingRule
	IsEnabled   bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// RoutingRule belongs to one policy. All configured conditions must match.
type RoutingRule struct {
	ID            string
	Name          string
	PolicyID      string
	Priority      uint32 // Lower numbers take precedence.
	Host          string
	Path          string
	PathMatchType PathMatchType
	Method        string
	Headers       map[string]string
	TargetPoolID  string
	IsEnabled     bool
}

func NewRoutingPolicy() RoutingPolicy {
	return RoutingPolicy{Rules: []RoutingRule{}, IsEnabled: true}
}

func NewRoutingRule(policyID string) RoutingRule {
	return RoutingRule{PolicyID: policyID, PathMatchType: PathExact, Headers: make(map[string]string), IsEnabled: true}
}

// ValidateRouting checks the listener's policy reference before resolving IDs.
func (l Listener) ValidateRouting() error {
	if l.RoutingPolicyID != nil && (l.Protocol != ProtocolHTTP || strings.TrimSpace(*l.RoutingPolicyID) == "") {
		return fmt.Errorf("routing requires an HTTP listener and a nonempty policy ID")
	}
	return nil
}

// Validate checks a policy after IDs are assigned. Pool lookup belongs to the configuration manager.
func (p RoutingPolicy) Validate() error {
	if strings.TrimSpace(p.ID) == "" || strings.TrimSpace(p.Name) == "" {
		return fmt.Errorf("routing policy requires an ID and name")
	}
	seen := make(map[uint32]bool)
	ids := make(map[string]bool)
	for i, r := range p.Rules {
		if strings.TrimSpace(r.ID) == "" || ids[r.ID] || strings.TrimSpace(r.Name) == "" || r.PolicyID != p.ID {
			return fmt.Errorf("rule %d requires a unique ID, name and matching policy ID", i)
		}
		ids[r.ID] = true
		if seen[r.Priority] {
			return fmt.Errorf("duplicate priority %d", r.Priority)
		}
		seen[r.Priority] = true
		if strings.TrimSpace(r.TargetPoolID) == "" {
			return fmt.Errorf("rule %s requires a target pool", r.ID)
		}
		if strings.TrimSpace(r.Host) == "" && r.Path == "" && strings.TrimSpace(r.Method) == "" && len(r.Headers) == 0 {
			return fmt.Errorf("rule %s requires a condition", r.ID)
		}
		if r.Path != "" && (!strings.HasPrefix(r.Path, "/") || (r.PathMatchType != PathExact && r.PathMatchType != PathPrefix)) {
			return fmt.Errorf("rule %s requires an absolute path and exact or prefix matching", r.ID)
		}
		names := make(map[string]bool)
		for key := range r.Headers {
			k := strings.ToLower(key)
			if strings.TrimSpace(k) == "" || names[k] {
				return fmt.Errorf("rule %s requires distinct nonempty header names", r.ID)
			}
			names[k] = true
		}
	}
	return nil
}
