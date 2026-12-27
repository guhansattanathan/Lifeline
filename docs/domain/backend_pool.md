# Backend pool

A [listener](listener.md) accepts traffic. A [backend pool](../../internal/domain/backend_pool.go) groups servers that can handle that traffic and chooses which eligible server receives it. Multiple listeners and HTTP routing rules can share a pool.

For example, an HTTPS listener on port 443 can terminate TLS and send HTTP requests to an API pool. With round robin and two healthy servers, successive requests alternate between them. Enabling TLS on the pool encrypts the second connection too.

## Property reference

Start with `NewBackendPool()` and supply the name and protocol. The management layer will assign the ID and timestamps.

| Property | Go type | Required | Default | Purpose |
| --- | --- | --- | --- | --- |
| ID | string | Generated | UUID | Stable pool identifier |
| Name | string | Yes | — | Display name |
| Description | string | No | Empty | What the pool serves |
| Servers | []BackendServer | No | Empty slice | Members can be added or removed |
| Protocol | Protocol | Yes | — | tcp or http, matching every referring listener |
| Algorithm | Algorithm | No | round_robin | Selects an eligible server |
| HealthCheckPolicyID | `*string` | No | nil | References a shared [health check policy](health_check_policy.md) |
| AffinityPolicyID | `*string` | No | nil | References a shared [affinity policy](affinity_policy.md) |
| RateLimitPolicyID | `*string` | No | nil | [Rate limit](rate_limit_policy.md) across all traffic entering this pool |
| TLSEnabled | bool | No | false | Initiates TLS to each selected backend |
| TLSPolicyID | `*string` | No | nil | References a backend [TLS policy](tls_policy.md) |
| ConnectTimeout | time.Duration | No | 5s | Time allowed to establish a backend connection |
| ResponseTimeout | time.Duration | No | 30s | Time to wait for an HTTP response after sending a request |
| MaxConnections | uint32 | No | 0 (unlimited) | Caps backend connections across all members and referring listeners |
| IsEnabled | bool | No | true | Allows new traffic to use the pool |
| CreatedAt | time.Time | Generated | Creation time | First saved |
| UpdatedAt | time.Time | Generated | Current time | Last saved |

The listener limits incoming connections. The pool limits outgoing connections. An empty pool can be configured but has no destination for traffic. Each [backend server](backend_server.md) references its parent pool by ID.

## Protocol and TLS

`CompatibleWith` checks each listener and pool pairing. Both must use the same protocol. The administrator chooses backend TLS independently of whether the server has a private IP.

| Listener | Pool TLS off | Pool TLS on |
| --- | --- | --- |
| HTTP | Plain HTTP | HTTPS to backend |
| HTTPS with termination | Plain HTTP | New HTTPS session to backend |
| TCP with TLS disabled or terminated | Forward bytes | New TLS session to backend |
| TCP with passthrough | Relay the client's encrypted stream | Incompatible |

Passthrough keeps the client's TLS session intact across two TCP connections. Pool TLS stays off because the backend already receives encrypted traffic. When Lifeline initiates TLS, the engine must verify the backend certificate.

## Selection algorithms

| Stored value | Selection rule |
| --- | --- |
| `round_robin` | Take turns across eligible servers |
| `weighted_round_robin` | Allocate turns according to each server's weight |
| `ip_hash` | Use the client IP to choose a server |
| `least_connections` | Prefer the fewest active connections |
| `least_response_time` | Prefer lower observed response times |

The model records the selection. The engine will implement these algorithms and track live health, latency and connection counts separately.
