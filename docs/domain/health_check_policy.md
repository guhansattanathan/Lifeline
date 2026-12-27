# Health check policy

A [backend pool](backend_pool.md) references a [HealthCheckPolicy](../../internal/domain/health_check_policy.go) through HealthCheckPolicyID. Several pools can share the settings. Each [server membership](backend_server.md) has its own health status, counters, last error and probe latency. These belong to the running engine.

## Example

A database pool sends TCP traffic to each server on port 5432. Each server also exposes an HTTPS readiness endpoint. Set Protocol to `http`, TLSEnabled to `true`, Port to `9090` and Path to `/ready`. Lifeline can then check each server independently without changing database traffic.

## Property reference

Use NewHealthCheckPolicy with the desired probe protocol and supply a name. The management layer assigns the ID and timestamps.

| Property | Go type | Required | Default | Purpose |
| --- | --- | --- | --- | --- |
| ID | string | Generated | UUID | Shared policy identifier |
| Name | string | Yes | — | Display name |
| Description | string | No | Empty | What the check measures |
| Protocol | Protocol | Yes | — | tcp or http, independent of pool traffic |
| TLSEnabled | bool | No | false | Use TLS for active probes, including HTTPS for HTTP |
| TLSPolicyID | `*string` | No | nil | Optional [TLS policy](tls_policy.md) for encrypted probes |
| Interval | time.Duration | Active | 5s | Time between probes |
| Timeout | time.Duration | Active | 2s | Time allowed per probe |
| HealthyThreshold | uint16 | Yes | 2 | Consecutive successes for recovery |
| UnhealthyThreshold | uint16 | Yes | 3 | Consecutive failures before exclusion |
| Path | string | Active HTTP | /health | Request path starting with / |
| Method | string | Active HTTP | GET | HTTP method |
| ExpectedStatusCodes | []uint16 | Active HTTP | [200] | A matching response counts as success |
| Port | `*uint16` | No | nil | Override the member's port for probes only |
| ActiveEnabled | bool | No | true | Schedule periodic probes |
| PassiveEnabled | bool | No | true | Observe failures in actual upstream traffic |
| IsEnabled | bool | No | true | Master switch for both checks |
| CreatedAt | time.Time | Generated | Creation time | First saved |
| UpdatedAt | time.Time | Generated | Current time | Last saved |

## Checks and recovery

Active TCP checks test connection establishment, including a handshake if TLS is enabled. Active HTTP checks also test the response status. Passive checks observe live traffic, such as upstream timeouts or connection failures. The HTTP probe status list applies only to active checks.

With the defaults, a healthy server that fails three consecutive probes stops receiving new traffic. Two consecutive successful probes restore eligibility. Other members keep their own counters.

## Validation and implementation scope

Thresholds must be positive. Active checks require positive durations and a nonzero port if supplied. Active HTTP checks also require a valid method, path and at least one status code from 100 through 599. TCP and passive-only checks ignore HTTP probe fields.

The model validates settings and resolves the probe port. Probe scheduling, combining active and passive results, and recovery when only passive checks are enabled remain engine design decisions.
