package api

import (
	"encoding/json"
	"net/netip"
	"strings"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func registerListenersAndPolicies(route registerRoute) {
	listenerResource().register(route, "/api/v1/listeners")

	healthCheckPolicyResource().register(route, "/api/v1/health-check-policies")

	rateLimitPolicyResource().register(route, "/api/v1/rate-limit-policies")

	affinityPolicyResource().register(route, "/api/v1/affinity-policies")

	routingPolicyResource().register(route, "/api/v1/routing-policies")
	route("/api/v1/routing-policies/{policy}/rules", "GET, HEAD, POST", routingRules)
	route("/api/v1/routing-policies/{policy}/rules/{rule}", "GET, HEAD, PATCH, DELETE", routingRules)
}

func listenerResource() resource[domain.Listener] {
	return resource[domain.Listener]{
		items: func(s *config.Snapshot) *[]domain.Listener { return &s.Listeners },
		create: func(s *config.Snapshot, input patch) domain.Listener {
			mode := domain.TLSDisabled
			if raw, ok := input["tls_mode"]; ok {
				_ = json.Unmarshal(raw, &mode)
			}
			return s.Settings.NewListener(mode)
		},
		metadata: func(p *domain.Listener) (*string, *time.Time, *time.Time) { return &p.ID, &p.CreatedAt, &p.UpdatedAt },
		editable: func(p *domain.Listener) fields {
			return fields{
				"name":                 &p.Name,
				"description":          &p.Description,
				"bind_address":         &p.BindAddress,
				"port":                 &p.Port,
				"protocol":             &p.Protocol,
				"tls_mode":             &p.TLSMode,
				"tls_policy_id":        &p.TLSPolicyID,
				"default_pool_id":      &p.DefaultPoolID,
				"routing_policy_id":    &p.RoutingPolicyID,
				"rate_limit_policy_id": &p.RateLimitPolicyID,
				"max_connections":      &p.MaxConnections,
				"idle_timeout":         &p.IdleTimeout,
				"is_enabled":           &p.IsEnabled,
			}
		},
		enrich: func(p *domain.Listener, f fields) { f["mode"] = p.Mode() },
		check: func(p *domain.Listener, input patch) error {
			if strings.TrimSpace(p.Name) == "" || p.Port == 0 || strings.TrimSpace(p.DefaultPoolID) == "" {
				return invalidField("listener requires a name, port and default_pool_id")
			}
			if _, err := netip.ParseAddr(p.BindAddress); err != nil && p.BindAddress != domain.BindDualStack {
				return invalidField("bind_address must be an IP address or *")
			}
			if p.TLSMode != domain.TLSTermination && input["tls_policy_id"] == nil {
				p.TLSPolicyID = nil
			}
			return nil
		},
	}
}

func healthCheckPolicyResource() resource[domain.HealthCheckPolicy] {
	return resource[domain.HealthCheckPolicy]{
		items: func(s *config.Snapshot) *[]domain.HealthCheckPolicy { return &s.HealthCheckPolicies },
		create: func(s *config.Snapshot, input patch) domain.HealthCheckPolicy {
			var protocol domain.Protocol
			// The field decoder below reports malformed values.
			_ = json.Unmarshal(input["protocol"], &protocol)
			return s.Settings.NewHealthCheckPolicy(protocol, string(input["tls_enabled"]) == "true")
		},
		metadata: func(p *domain.HealthCheckPolicy) (*string, *time.Time, *time.Time) {
			return &p.ID, &p.CreatedAt, &p.UpdatedAt
		},
		editable: func(p *domain.HealthCheckPolicy) fields {
			return fields{
				"name":                  &p.Name,
				"description":           &p.Description,
				"protocol":              &p.Protocol,
				"tls_enabled":           &p.TLSEnabled,
				"tls_policy_id":         &p.TLSPolicyID,
				"interval":              &p.Interval,
				"timeout":               &p.Timeout,
				"healthy_threshold":     &p.HealthyThreshold,
				"unhealthy_threshold":   &p.UnhealthyThreshold,
				"path":                  &p.Path,
				"method":                &p.Method,
				"expected_status_codes": &p.ExpectedStatusCodes,
				"port":                  &p.Port,
				"active_enabled":        &p.ActiveEnabled,
				"passive_enabled":       &p.PassiveEnabled,
				"is_enabled":            &p.IsEnabled,
			}
		},
		check: func(p *domain.HealthCheckPolicy, input patch) error {
			if p.Port != nil && *p.Port == 0 {
				return invalidField("probe port must be positive or null")
			}
			if !p.TLSEnabled && input["tls_policy_id"] == nil {
				p.TLSPolicyID = nil
			}
			return nil
		},
	}
}

func rateLimitPolicyResource() resource[domain.RateLimitPolicy] {
	return resource[domain.RateLimitPolicy]{
		items:  func(s *config.Snapshot) *[]domain.RateLimitPolicy { return &s.RateLimitPolicies },
		create: func(s *config.Snapshot, input patch) domain.RateLimitPolicy { return domain.NewRateLimitPolicy() },
		metadata: func(p *domain.RateLimitPolicy) (*string, *time.Time, *time.Time) {
			return &p.ID, &p.CreatedAt, &p.UpdatedAt
		},
		editable: func(p *domain.RateLimitPolicy) fields {
			return fields{
				"name":        &p.Name,
				"description": &p.Description,
				"algorithm":   &p.Algorithm,
				"limit":       &p.Limit,
				"interval":    &p.Interval,
				"burst":       &p.Burst,
				"scope":       &p.Scope,
				"header_name": &p.HeaderName,
				"is_enabled":  &p.IsEnabled,
			}
		},
	}
}

func affinityPolicyResource() resource[domain.AffinityPolicy] {
	return resource[domain.AffinityPolicy]{
		items:  func(s *config.Snapshot) *[]domain.AffinityPolicy { return &s.AffinityPolicies },
		create: func(s *config.Snapshot, input patch) domain.AffinityPolicy { return domain.NewAffinityPolicy() },
		metadata: func(p *domain.AffinityPolicy) (*string, *time.Time, *time.Time) {
			return &p.ID, &p.CreatedAt, &p.UpdatedAt
		},
		editable: func(p *domain.AffinityPolicy) fields {
			return fields{
				"name":             &p.Name,
				"description":      &p.Description,
				"type":             &p.Type,
				"ttl":              &p.TTL,
				"cookie_name":      &p.CookieName,
				"cookie_secure":    &p.CookieSecure,
				"cookie_http_only": &p.CookieHTTPOnly,
				"cookie_same_site": &p.CookieSameSite,
				"is_enabled":       &p.IsEnabled,
			}
		},
	}
}

func routingPolicyResource() resource[domain.RoutingPolicy] {
	return resource[domain.RoutingPolicy]{
		items:  func(s *config.Snapshot) *[]domain.RoutingPolicy { return &s.RoutingPolicies },
		create: func(s *config.Snapshot, input patch) domain.RoutingPolicy { return domain.NewRoutingPolicy() },
		metadata: func(p *domain.RoutingPolicy) (*string, *time.Time, *time.Time) {
			return &p.ID, &p.CreatedAt, &p.UpdatedAt
		},
		editable: func(p *domain.RoutingPolicy) fields {
			return fields{
				"name":        &p.Name,
				"description": &p.Description,
				"is_enabled":  &p.IsEnabled,
			}
		},
		enrich: func(p *domain.RoutingPolicy, f fields) { f["rules"] = ruleList(p) },
	}
}
