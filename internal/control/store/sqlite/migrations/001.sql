CREATE TABLE certificates (
    id TEXT NOT NULL PRIMARY KEY CHECK (length(trim(id)) > 0),
    name TEXT NOT NULL,
    description TEXT NOT NULL,
    certificate_pem TEXT NOT NULL,
    private_key_ref TEXT NOT NULL,
    domains TEXT NOT NULL CHECK (json_valid(domains)),
    issuer TEXT NOT NULL,
    serial_number TEXT NOT NULL,
    not_before DATETIME NOT NULL,
    not_after DATETIME NOT NULL,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

CREATE TABLE tls_policies (
    id TEXT NOT NULL PRIMARY KEY CHECK (length(trim(id)) > 0),
    name TEXT NOT NULL,
    description TEXT NOT NULL,
    min_version INTEGER NOT NULL,
    max_version INTEGER NOT NULL,
    cipher_suites TEXT NOT NULL CHECK (json_valid(cipher_suites)),
    server_name TEXT NOT NULL,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

CREATE TABLE health_check_policies (
    id TEXT NOT NULL PRIMARY KEY CHECK (length(trim(id)) > 0),
    name TEXT NOT NULL,
    description TEXT NOT NULL,
    protocol TEXT NOT NULL,
    tls_enabled INTEGER NOT NULL CHECK (tls_enabled IN (0, 1)),
    tls_policy_id TEXT REFERENCES tls_policies(id),
    interval INTEGER NOT NULL,
    timeout INTEGER NOT NULL,
    healthy_threshold INTEGER NOT NULL,
    unhealthy_threshold INTEGER NOT NULL,
    path TEXT NOT NULL,
    method TEXT NOT NULL,
    expected_status_codes TEXT NOT NULL CHECK (json_valid(expected_status_codes)),
    port TEXT NOT NULL CHECK (port BETWEEN 1 AND 65535),
    active_enabled INTEGER NOT NULL CHECK (active_enabled IN (0, 1)),
    passive_enabled INTEGER NOT NULL CHECK (passive_enabled IN (0, 1)),
    is_enabled INTEGER NOT NULL CHECK (is_enabled IN (0, 1)),
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

CREATE TABLE rate_limit_policies (
    id TEXT NOT NULL PRIMARY KEY CHECK (length(trim(id)) > 0),
    name TEXT NOT NULL,
    description TEXT NOT NULL,
    algorithm TEXT NOT NULL,
    request_limit INTEGER NOT NULL,
    interval INTEGER NOT NULL,
    burst INTEGER NOT NULL,
    scope TEXT NOT NULL,
    header_name TEXT NOT NULL,
    is_enabled INTEGER NOT NULL CHECK (is_enabled IN (0, 1)),
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

CREATE TABLE affinity_policies (
    id TEXT NOT NULL PRIMARY KEY CHECK (length(trim(id)) > 0),
    name TEXT NOT NULL,
    description TEXT NOT NULL,
    type TEXT NOT NULL,
    ttl INTEGER NOT NULL,
    cookie_name TEXT NOT NULL,
    cookie_secure INTEGER NOT NULL CHECK (cookie_secure IN (0, 1)),
    cookie_http_only INTEGER NOT NULL CHECK (cookie_http_only IN (0, 1)),
    cookie_same_site TEXT NOT NULL,
    is_enabled INTEGER NOT NULL CHECK (is_enabled IN (0, 1)),
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

CREATE TABLE backend_pools (
    id TEXT NOT NULL PRIMARY KEY CHECK (length(trim(id)) > 0),
    name TEXT NOT NULL,
    description TEXT NOT NULL,
    protocol TEXT NOT NULL,
    algorithm TEXT NOT NULL,
    health_check_policy_id TEXT REFERENCES health_check_policies(id),
    affinity_policy_id TEXT REFERENCES affinity_policies(id),
    rate_limit_policy_id TEXT REFERENCES rate_limit_policies(id),
    tls_enabled INTEGER NOT NULL CHECK (tls_enabled IN (0, 1)),
    tls_policy_id TEXT REFERENCES tls_policies(id),
    connect_timeout INTEGER NOT NULL,
    response_timeout INTEGER NOT NULL,
    max_connections INTEGER NOT NULL,
    is_enabled INTEGER NOT NULL CHECK (is_enabled IN (0, 1)),
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

CREATE TABLE backend_servers (
    id TEXT NOT NULL PRIMARY KEY CHECK (length(trim(id)) > 0),
    name TEXT NOT NULL,
    description TEXT NOT NULL,
    pool_id TEXT NOT NULL REFERENCES backend_pools(id),
    address TEXT NOT NULL,
    port INTEGER NOT NULL CHECK (port BETWEEN 1 AND 65535),
    weight INTEGER NOT NULL,
    rate_limit_policy_id TEXT REFERENCES rate_limit_policies(id),
    max_connections INTEGER NOT NULL,
    is_enabled INTEGER NOT NULL CHECK (is_enabled IN (0, 1)),
    is_backup INTEGER NOT NULL CHECK (is_backup IN (0, 1)),
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

CREATE TABLE routing_policies (
    id TEXT NOT NULL PRIMARY KEY CHECK (length(trim(id)) > 0),
    name TEXT NOT NULL,
    description TEXT NOT NULL,
    is_enabled INTEGER NOT NULL CHECK (is_enabled IN (0, 1)),
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

CREATE TABLE routing_rules (
    id TEXT NOT NULL PRIMARY KEY CHECK (length(trim(id)) > 0),
    name TEXT NOT NULL,
    policy_id TEXT NOT NULL REFERENCES routing_policies(id),
    priority INTEGER NOT NULL,
    host TEXT NOT NULL,
    path TEXT NOT NULL,
    path_match_type TEXT NOT NULL,
    method TEXT NOT NULL,
    headers TEXT NOT NULL CHECK (json_valid(headers)),
    target_pool_id TEXT NOT NULL REFERENCES backend_pools(id),
    is_enabled INTEGER NOT NULL CHECK (is_enabled IN (0, 1)),
    UNIQUE (policy_id, priority)
);

CREATE TABLE listeners (
    id TEXT NOT NULL PRIMARY KEY CHECK (length(trim(id)) > 0),
    name TEXT NOT NULL,
    description TEXT NOT NULL,
    bind_address TEXT NOT NULL,
    port INTEGER NOT NULL CHECK (port BETWEEN 1 AND 65535),
    protocol TEXT NOT NULL,
    tls_mode TEXT NOT NULL,
    tls_policy_id TEXT REFERENCES tls_policies(id),
    default_pool_id TEXT NOT NULL REFERENCES backend_pools(id),
    routing_policy_id TEXT REFERENCES routing_policies(id),
    rate_limit_policy_id TEXT REFERENCES rate_limit_policies(id),
    max_connections INTEGER NOT NULL,
    idle_timeout INTEGER NOT NULL,
    is_enabled INTEGER NOT NULL CHECK (is_enabled IN (0, 1)),
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

CREATE TABLE global_settings (
    id INTEGER PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    instance_name TEXT NOT NULL,
    log_level TEXT NOT NULL,
    metrics_enabled INTEGER NOT NULL CHECK (metrics_enabled IN (0, 1)),
    graceful_shutdown_timeout INTEGER NOT NULL,
    default_algorithm TEXT NOT NULL,
    default_connect_timeout INTEGER NOT NULL,
    default_response_timeout INTEGER NOT NULL,
    default_idle_timeout INTEGER NOT NULL,
    default_bind_address TEXT NOT NULL,
    default_max_connections INTEGER NOT NULL,
    default_health_check_policy_id TEXT REFERENCES health_check_policies(id),
    default_rate_limit_policy_id TEXT REFERENCES rate_limit_policies(id),
    default_affinity_policy_id TEXT REFERENCES affinity_policies(id),
    default_tls_policy_id TEXT REFERENCES tls_policies(id),
    updated_at DATETIME NOT NULL
);

CREATE TABLE tls_policy_certificates (
    tls_policy_id TEXT NOT NULL REFERENCES tls_policies(id),
    certificate_id TEXT NOT NULL REFERENCES certificates(id),
    role TEXT NOT NULL CHECK (role IN ('identity','trust')),
    position INTEGER NOT NULL CHECK (position >= 0),
    PRIMARY KEY (tls_policy_id, certificate_id, role),
    UNIQUE (tls_policy_id, role, position)
);

CREATE INDEX health_check_policies_tls_policy_id ON health_check_policies(tls_policy_id);
CREATE INDEX backend_pools_health_check_policy_id ON backend_pools(health_check_policy_id);
CREATE INDEX backend_pools_affinity_policy_id ON backend_pools(affinity_policy_id);
CREATE INDEX backend_pools_rate_limit_policy_id ON backend_pools(rate_limit_policy_id);
CREATE INDEX backend_pools_tls_policy_id ON backend_pools(tls_policy_id);
CREATE INDEX backend_servers_pool_id ON backend_servers(pool_id);
CREATE INDEX backend_servers_rate_limit_policy_id ON backend_servers(rate_limit_policy_id);
CREATE INDEX routing_rules_target_pool_id ON routing_rules(target_pool_id);
CREATE INDEX listeners_tls_policy_id ON listeners(tls_policy_id);
CREATE INDEX listeners_default_pool_id ON listeners(default_pool_id);
CREATE INDEX listeners_routing_policy_id ON listeners(routing_policy_id);
CREATE INDEX listeners_rate_limit_policy_id ON listeners(rate_limit_policy_id);
CREATE INDEX certificate_usage ON tls_policy_certificates(certificate_id);
