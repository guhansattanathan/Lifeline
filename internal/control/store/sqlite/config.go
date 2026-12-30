package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

var _ config.Store = (*Store)(nil)

type certificateLink struct {
	policy, certificate, role string
	position                  int
}

var linkRows = table[certificateLink]{
	name: "tls_policy_certificates", columns: "tls_policy_id, certificate_id, role, position", order: "tls_policy_id, role, position",
	fields: func(l *certificateLink) []any { return []any{&l.policy, &l.certificate, &l.role, &l.position} },
}

func (s *Store) Load(ctx context.Context) (config.Snapshot, error) {
	var c config.Snapshot
	err := s.transaction(ctx, func(tx *sql.Tx) error { return readSnapshot(tx, &c) })
	if err != nil {
		return config.Snapshot{}, err
	}
	return c, nil
}

// Update edits a fresh snapshot atomically. The callback must not reenter the store.
func (s *Store) Update(ctx context.Context, edit func(*config.Snapshot) error) error {
	return s.UpdateAudited(ctx, nil, edit)
}

func (s *Store) UpdateAudited(ctx context.Context, event *config.AuditEvent, edit func(*config.Snapshot) error) error {
	return s.transaction(ctx, func(tx *sql.Tx) error {
		var c config.Snapshot
		if err := readSnapshot(tx, &c); err != nil {
			return err
		}
		if err := edit(&c); err != nil {
			return err
		}
		if err := replaceSnapshot(tx, &c); err != nil {
			return err
		}
		if event != nil {
			return insertAudit(tx, *event)
		}
		return nil
	})
}

func readSnapshot(tx *sql.Tx, c *config.Snapshot) error {
	var (
		settings []domain.GlobalSettings
		servers  []domain.BackendServer
		rules    []domain.RoutingRule
		links    []certificateLink
	)
	if err := certificateRows.read(tx, &c.Certificates); err != nil {
		return err
	}
	if err := tlsPolicyRows.read(tx, &c.TLSPolicies); err != nil {
		return err
	}
	if err := healthCheckPolicyRows.read(tx, &c.HealthCheckPolicies); err != nil {
		return err
	}
	if err := rateLimitPolicyRows.read(tx, &c.RateLimitPolicies); err != nil {
		return err
	}
	if err := affinityPolicyRows.read(tx, &c.AffinityPolicies); err != nil {
		return err
	}
	if err := backendPoolRows.read(tx, &c.Pools); err != nil {
		return err
	}
	if err := routingPolicyRows.read(tx, &c.RoutingPolicies); err != nil {
		return err
	}
	if err := listenerRows.read(tx, &c.Listeners); err != nil {
		return err
	}
	if err := globalSettingsRows.read(tx, &settings); err != nil {
		return err
	}
	if err := backendServerRows.read(tx, &servers); err != nil {
		return err
	}
	if err := routingRuleRows.read(tx, &rules); err != nil {
		return err
	}
	if err := linkRows.read(tx, &links); err != nil {
		return err
	}
	if len(settings) != 1 {
		return fmt.Errorf("expected one global settings row")
	}
	c.Settings = settings[0]
	pools := map[string]*domain.BackendPool{}
	for i, p := range c.Pools {
		pools[p.ID] = &c.Pools[i]
	}
	for _, s := range servers {
		p := pools[s.PoolID]
		if p == nil {
			return fmt.Errorf("missing pool %q", s.PoolID)
		}
		p.Servers = append(p.Servers, s)
	}
	routes := map[string]*domain.RoutingPolicy{}
	for i, p := range c.RoutingPolicies {
		routes[p.ID] = &c.RoutingPolicies[i]
	}
	for _, r := range rules {
		p := routes[r.PolicyID]
		if p == nil {
			return fmt.Errorf("missing routing policy %q", r.PolicyID)
		}
		p.Rules = append(p.Rules, r)
	}
	policies := map[string]*domain.TLSPolicy{}
	for i, p := range c.TLSPolicies {
		policies[p.ID] = &c.TLSPolicies[i]
	}
	for _, l := range links {
		p := policies[l.policy]
		if p == nil {
			return fmt.Errorf("missing TLS policy %q", l.policy)
		}
		if l.role == "trust" {
			p.TrustedCAIDs = append(p.TrustedCAIDs, l.certificate)
		} else {
			p.CertificateIDs = append(p.CertificateIDs, l.certificate)
		}
	}
	return nil
}

func replaceSnapshot(tx *sql.Tx, c *config.Snapshot) error {
	if err := c.Settings.Validate(); err != nil {
		return err
	}
	settings := []domain.GlobalSettings{c.Settings}
	var (
		servers []domain.BackendServer
		rules   []domain.RoutingRule
		links   []certificateLink
	)
	for _, p := range c.Pools {
		for _, s := range p.Servers {
			if s.PoolID != p.ID {
				return fmt.Errorf("server %q has mismatched pool", s.ID)
			}
			servers = append(servers, s)
		}
	}
	for _, p := range c.RoutingPolicies {
		if err := p.Validate(); err != nil {
			return err
		}
		for _, r := range p.Rules {
			if r.PolicyID != p.ID {
				return fmt.Errorf("rule %q has mismatched policy", r.ID)
			}
			rules = append(rules, r)
		}
	}
	for _, p := range c.TLSPolicies {
		if err := p.Validate(); err != nil {
			return err
		}
		for i, id := range p.CertificateIDs {
			links = append(links, certificateLink{p.ID, id, "identity", i})
		}
		for i, id := range p.TrustedCAIDs {
			links = append(links, certificateLink{p.ID, id, "trust", i})
		}
	}
	for _, p := range c.AffinityPolicies {
		if err := p.Validate(); err != nil {
			return err
		}
	}
	for _, p := range c.HealthCheckPolicies {
		if err := p.Validate(); err != nil {
			return err
		}
	}
	for _, p := range c.RateLimitPolicies {
		if err := p.Validate(); err != nil {
			return err
		}
	}
	for _, l := range c.Listeners {
		if err := l.ValidateRouting(); err != nil {
			return err
		}
	}
	// Delete children first, then insert parents first. Readers see only committed snapshots.
	for _, name := range []string{linkRows.name, routingRuleRows.name, backendServerRows.name, globalSettingsRows.name, listenerRows.name, routingPolicyRows.name, backendPoolRows.name, affinityPolicyRows.name, rateLimitPolicyRows.name, healthCheckPolicyRows.name, tlsPolicyRows.name, certificateRows.name} {
		if _, err := tx.Exec("DELETE FROM " + name); err != nil {
			return err
		}
	}
	if err := certificateRows.insert(tx, c.Certificates); err != nil {
		return err
	}
	if err := tlsPolicyRows.insert(tx, c.TLSPolicies); err != nil {
		return err
	}
	if err := healthCheckPolicyRows.insert(tx, c.HealthCheckPolicies); err != nil {
		return err
	}
	if err := rateLimitPolicyRows.insert(tx, c.RateLimitPolicies); err != nil {
		return err
	}
	if err := affinityPolicyRows.insert(tx, c.AffinityPolicies); err != nil {
		return err
	}
	if err := backendPoolRows.insert(tx, c.Pools); err != nil {
		return err
	}
	if err := routingPolicyRows.insert(tx, c.RoutingPolicies); err != nil {
		return err
	}
	if err := listenerRows.insert(tx, c.Listeners); err != nil {
		return err
	}
	if err := globalSettingsRows.insert(tx, settings); err != nil {
		return err
	}
	if err := backendServerRows.insert(tx, servers); err != nil {
		return err
	}
	if err := routingRuleRows.insert(tx, rules); err != nil {
		return err
	}
	if err := linkRows.insert(tx, links); err != nil {
		return err
	}
	return nil
}
