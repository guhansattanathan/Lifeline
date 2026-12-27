# Global settings

Each Lifeline instance has one [GlobalSettings](../../internal/domain/global_settings.go) record. Instance controls govern Lifeline itself. Resource defaults only apply when creating something new.

## Copy on creation

Suppose Pool A was created with Round Robin. An administrator changes DefaultAlgorithm to Least Connections. Pool A keeps Round Robin, and a new Pool B starts with Least Connections. An administrator can still pick another algorithm for Pool B.

Policy references follow the same rule. Changing the default health policy from A to B leaves old pools pointing to A. Editing policy A itself still affects the pools using A. Only the ID is copied.

## Instance controls

| Property | Go type | Default | Purpose |
| --- | --- | --- | --- |
| InstanceName | string | Lifeline | Nonempty display name |
| LogLevel | LogLevel | info | debug, info, warn or error |
| MetricsEnabled | bool | true | Enable Prometheus metrics |
| GracefulShutdownTimeout | time.Duration | 30s | Time allowed to drain traffic |
| UpdatedAt | time.Time | Set on save | Last configuration update |

## Resource defaults

| Property | Go type | Default | Applied to |
| --- | --- | --- | --- |
| DefaultAlgorithm | Algorithm | round_robin | [Pool](backend_pool.md) server selection |
| DefaultConnectTimeout | time.Duration | 5s | Pool connection establishment |
| DefaultResponseTimeout | time.Duration | 30s | Pool HTTP responses |
| DefaultIdleTimeout | time.Duration | 60s | [Listener](listener.md) inactivity |
| DefaultBindAddress | string | 0.0.0.0 | Listener IP address or `*` for dual stack |
| DefaultMaxConnections | uint32 | 0 (unlimited) | Listener, pool and [server membership](backend_server.md), each independently |
| DefaultHealthCheckPolicyID | `*string` | nil | Pool [health checks](health_check_policy.md) |
| DefaultRateLimitPolicyID | `*string` | nil | Listener, pool and server [rate limits](rate_limit_policy.md) |
| DefaultAffinityPolicyID | `*string` | nil | Pool [session affinity](affinity_policy.md) |
| DefaultTLSPolicyID | `*string` | nil | [TLS policy](tls_policy.md) for terminating listeners, TLS-enabled pools and encrypted probes |

A default TLS policy never turns on encryption by itself. Timeouts must be positive. Optional references must be nil or nonblank.

## Creating resources in Go

Use `NewGlobalSettings()` for first-run defaults. Call the creation methods on the current settings value, then apply explicit user choices, including zero limits or cleared policy references. For example, `settings.NewBackendPool(false)` creates a pool with upstream TLS disabled. Package-level constructors use built-in defaults.

Existing resources should load their saved fields directly. Do not reapply defaults on edits or restarts. The future management layer must persist the single settings record, resolve policy IDs and check compatibility before saving resources. For example, a TCP pool cannot use cookie affinity.
