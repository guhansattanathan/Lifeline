package sqlite

import "github.com/guhansattanathan/LifelineLB/internal/domain"

var certificateRows = table[domain.Certificate]{
	name: "certificates", order: "id",
	columns: `id, name, description, certificate_pem, private_key_ref, sealed_key, domains, issuer, serial_number, not_before, not_after, created_at, updated_at`,
	fields: func(r *domain.Certificate) []any {
		return []any{
			&r.ID,
			&r.Name,
			&r.Description,
			&r.CertificatePEM,
			&r.PrivateKeyRef,
			&r.SealedKey,
			jsonField(&r.Domains),
			&r.Issuer,
			&r.SerialNumber,
			&r.NotBefore,
			&r.NotAfter,
			&r.CreatedAt,
			&r.UpdatedAt,
		}
	},
}

var tlsPolicyRows = table[domain.TLSPolicy]{
	name: "tls_policies", order: "id",
	columns: `id, name, description, min_version, max_version, cipher_suites, server_name, created_at, updated_at`,
	fields: func(r *domain.TLSPolicy) []any {
		return []any{
			&r.ID,
			&r.Name,
			&r.Description,
			&r.MinVersion,
			&r.MaxVersion,
			jsonField(&r.CipherSuites),
			&r.ServerName,
			&r.CreatedAt,
			&r.UpdatedAt,
		}
	},
}

var healthCheckPolicyRows = table[domain.HealthCheckPolicy]{
	name: "health_check_policies", order: "id",
	columns: `id, name, description, protocol, tls_enabled, tls_policy_id, interval, timeout, healthy_threshold, unhealthy_threshold, path, method, expected_status_codes, port, active_enabled, passive_enabled, is_enabled, created_at, updated_at`,
	fields: func(r *domain.HealthCheckPolicy) []any {
		return []any{
			&r.ID,
			&r.Name,
			&r.Description,
			&r.Protocol,
			&r.TLSEnabled,
			&r.TLSPolicyID,
			&r.Interval,
			&r.Timeout,
			&r.HealthyThreshold,
			&r.UnhealthyThreshold,
			&r.Path,
			&r.Method,
			jsonField(&r.ExpectedStatusCodes),
			&r.Port,
			&r.ActiveEnabled,
			&r.PassiveEnabled,
			&r.IsEnabled,
			&r.CreatedAt,
			&r.UpdatedAt,
		}
	},
}

var rateLimitPolicyRows = table[domain.RateLimitPolicy]{
	name: "rate_limit_policies", order: "id",
	columns: `id, name, description, algorithm, request_limit, interval, burst, scope, header_name, is_enabled, created_at, updated_at`,
	fields: func(r *domain.RateLimitPolicy) []any {
		return []any{
			&r.ID,
			&r.Name,
			&r.Description,
			&r.Algorithm,
			&r.Limit,
			&r.Interval,
			&r.Burst,
			&r.Scope,
			&r.HeaderName,
			&r.IsEnabled,
			&r.CreatedAt,
			&r.UpdatedAt,
		}
	},
}

var affinityPolicyRows = table[domain.AffinityPolicy]{
	name: "affinity_policies", order: "id",
	columns: `id, name, description, type, ttl, cookie_name, cookie_secure, cookie_http_only, cookie_same_site, is_enabled, created_at, updated_at`,
	fields: func(r *domain.AffinityPolicy) []any {
		return []any{
			&r.ID,
			&r.Name,
			&r.Description,
			&r.Type,
			&r.TTL,
			&r.CookieName,
			&r.CookieSecure,
			&r.CookieHTTPOnly,
			&r.CookieSameSite,
			&r.IsEnabled,
			&r.CreatedAt,
			&r.UpdatedAt,
		}
	},
}

var backendPoolRows = table[domain.BackendPool]{
	name: "backend_pools", order: "id",
	columns: `id, name, description, protocol, algorithm, health_check_policy_id, affinity_policy_id, rate_limit_policy_id, tls_enabled, tls_policy_id, connect_timeout, response_timeout, max_connections, is_enabled, created_at, updated_at`,
	fields: func(r *domain.BackendPool) []any {
		return []any{
			&r.ID,
			&r.Name,
			&r.Description,
			&r.Protocol,
			&r.Algorithm,
			&r.HealthCheckPolicyID,
			&r.AffinityPolicyID,
			&r.RateLimitPolicyID,
			&r.TLSEnabled,
			&r.TLSPolicyID,
			&r.ConnectTimeout,
			&r.ResponseTimeout,
			&r.MaxConnections,
			&r.IsEnabled,
			&r.CreatedAt,
			&r.UpdatedAt,
		}
	},
}

var backendServerRows = table[domain.BackendServer]{
	name: "backend_servers", order: "rowid",
	columns: `id, name, description, pool_id, address, port, weight, rate_limit_policy_id, max_connections, is_enabled, is_backup, created_at, updated_at`,
	fields: func(r *domain.BackendServer) []any {
		return []any{
			&r.ID,
			&r.Name,
			&r.Description,
			&r.PoolID,
			&r.Address,
			&r.Port,
			&r.Weight,
			&r.RateLimitPolicyID,
			&r.MaxConnections,
			&r.IsEnabled,
			&r.IsBackup,
			&r.CreatedAt,
			&r.UpdatedAt,
		}
	},
}

var routingPolicyRows = table[domain.RoutingPolicy]{
	name: "routing_policies", order: "id",
	columns: `id, name, description, is_enabled, created_at, updated_at`,
	fields: func(r *domain.RoutingPolicy) []any {
		return []any{
			&r.ID,
			&r.Name,
			&r.Description,
			&r.IsEnabled,
			&r.CreatedAt,
			&r.UpdatedAt,
		}
	},
}

var routingRuleRows = table[domain.RoutingRule]{
	name: "routing_rules", order: "policy_id, priority",
	columns: `id, name, policy_id, priority, host, path, path_match_type, method, headers, target_pool_id, is_enabled`,
	fields: func(r *domain.RoutingRule) []any {
		return []any{
			&r.ID,
			&r.Name,
			&r.PolicyID,
			&r.Priority,
			&r.Host,
			&r.Path,
			&r.PathMatchType,
			&r.Method,
			jsonField(&r.Headers),
			&r.TargetPoolID,
			&r.IsEnabled,
		}
	},
}

var listenerRows = table[domain.Listener]{
	name: "listeners", order: "id",
	columns: `id, name, description, bind_address, port, protocol, tls_mode, tls_policy_id, default_pool_id, routing_policy_id, rate_limit_policy_id, max_connections, idle_timeout, is_enabled, created_at, updated_at`,
	fields: func(r *domain.Listener) []any {
		return []any{
			&r.ID,
			&r.Name,
			&r.Description,
			&r.BindAddress,
			&r.Port,
			&r.Protocol,
			&r.TLSMode,
			&r.TLSPolicyID,
			&r.DefaultPoolID,
			&r.RoutingPolicyID,
			&r.RateLimitPolicyID,
			&r.MaxConnections,
			&r.IdleTimeout,
			&r.IsEnabled,
			&r.CreatedAt,
			&r.UpdatedAt,
		}
	},
}

var globalSettingsRows = table[domain.GlobalSettings]{
	name: "global_settings", order: "id",
	columns: `instance_name, log_level, metrics_enabled, graceful_shutdown_timeout, default_algorithm, default_connect_timeout, default_response_timeout, default_idle_timeout, default_bind_address, default_max_connections, default_health_check_policy_id, default_rate_limit_policy_id, default_affinity_policy_id, default_tls_policy_id, updated_at`,
	fields: func(r *domain.GlobalSettings) []any {
		return []any{
			&r.InstanceName,
			&r.LogLevel,
			&r.MetricsEnabled,
			&r.GracefulShutdownTimeout,
			&r.DefaultAlgorithm,
			&r.DefaultConnectTimeout,
			&r.DefaultResponseTimeout,
			&r.DefaultIdleTimeout,
			&r.DefaultBindAddress,
			&r.DefaultMaxConnections,
			&r.DefaultHealthCheckPolicyID,
			&r.DefaultRateLimitPolicyID,
			&r.DefaultAffinityPolicyID,
			&r.DefaultTLSPolicyID,
			&r.UpdatedAt,
		}
	},
}
