package api

import (
	"net/http"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func settingsFields(g *domain.GlobalSettings) fields {
	return fields{
		"instance_name":                  &g.InstanceName,
		"log_level":                      &g.LogLevel,
		"metrics_enabled":                &g.MetricsEnabled,
		"graceful_shutdown_timeout":      &g.GracefulShutdownTimeout,
		"default_algorithm":              &g.DefaultAlgorithm,
		"default_connect_timeout":        &g.DefaultConnectTimeout,
		"default_response_timeout":       &g.DefaultResponseTimeout,
		"default_idle_timeout":           &g.DefaultIdleTimeout,
		"default_bind_address":           &g.DefaultBindAddress,
		"default_max_connections":        &g.DefaultMaxConnections,
		"default_health_check_policy_id": &g.DefaultHealthCheckPolicyID,
		"default_rate_limit_policy_id":   &g.DefaultRateLimitPolicyID,
		"default_affinity_policy_id":     &g.DefaultAffinityPolicyID,
		"default_tls_policy_id":          &g.DefaultTLSPolicyID,
	}
}
func settings(s *config.Snapshot, r *http.Request, input patch) (any, error) {
	g := &s.Settings
	f := settingsFields(g)
	if input != nil {
		if err := f.apply(input); err != nil {
			return nil, err
		}
		g.UpdatedAt = time.Now().UTC()
	}
	f["updated_at"] = g.UpdatedAt
	return f.view(), nil
}
