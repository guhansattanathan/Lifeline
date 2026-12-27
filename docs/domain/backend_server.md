# Backend server

A [BackendServer](../../internal/domain/backend_server.go) represents one endpoint in one [backend pool](backend_pool.md). An endpoint is an address and port. The record has its own ID and references its parent by PoolID, so renaming the pool leaves the relationship intact.

## Sharing one endpoint

Use one pool when several listeners need the same settings. Use separate records when the same endpoint needs different roles or limits in different pools. These abbreviated IDs illustrate the relationship.

| ID | PoolID | Address | Port | Role | MaxConnections |
| --- | --- | --- | --- | --- | --- |
| srv-a | pool-public | api.internal | 8080 | Primary | 100 |
| srv-b | pool-internal | api.internal | 8080 | Backup | 20 |

Disabling srv-a leaves srv-b enabled. If both records serve traffic, they can use up to 120 connections combined, subject to pool limits. They share the same server capacity and both lose service if that endpoint fails.

## Property reference

Call `NewBackendServer(poolID)` with the owning pool's ID, then supply the name, address and port. The management layer will assign IDs and timestamps.

| Property | Go type | Required | Default | Purpose |
| --- | --- | --- | --- | --- |
| ID | string | Generated | UUID | Identifies this membership |
| Name | string | Yes | — | Display name |
| Description | string | No | Empty | Describes the server's role |
| PoolID | string | Yes | — | Must match the owning pool's ID |
| Address | string | Yes | — | IPv4, IPv6 or resolvable hostname without a port |
| Port | uint16 | Yes | — | Destination port from 1 to 65535 |
| Weight | uint16 | No | 1 | Relative traffic share for weighted algorithms |
| RateLimitPolicyID | `*string` | No | nil | [Rate limit](rate_limit_policy.md) for this membership |
| MaxConnections | uint32 | No | 0 (unlimited) | Concurrent connections through this membership |
| IsEnabled | bool | No | true | Allows new traffic |
| IsBackup | bool | No | false | Receives traffic only when no primary is eligible |
| CreatedAt | time.Time | Generated | Creation time | When the record was created |
| UpdatedAt | time.Time | Generated | Current time | When the record was last saved |

## Traffic selection

The pool selects eligible primaries first, then eligible backups if necessary. Under weighted round robin, two eligible primaries with weights 3 and 1 receive roughly 75% and 25% of traffic. An idle backup does not participate in that split.

The pool defines protocol, TLS, balancing algorithm and health check policy. The engine tracks live health, latency and connection counts separately. A server can be enabled but unhealthy.
