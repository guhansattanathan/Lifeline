# Rate limit policy

A [RateLimitPolicy](../../internal/domain/rate_limit_policy.go) controls how quickly Lifeline admits traffic. MaxConnections separately limits how many connections can stay open at once. Administrators configure both in Lifeline. Backend applications need no changes.

## Where limits apply

| Optional RateLimitPolicyID on | What shares the allowance |
| --- | --- |
| [Listener](listener.md) | Traffic entering this listener |
| [Backend pool](backend_pool.md) | Traffic reaching this pool from all listeners |
| [Backend server](backend_server.md) | Traffic to this membership within its pool |

One policy can supply settings to many resources. Each attachment has independent counters. Two records for the same physical server therefore do not enforce a combined machine limit. A missing reference or disabled policy skips that level.

## Properties

Use NewRateLimitPolicy and supply a name. The management layer will assign IDs and timestamps.

| Property | Go type | Required | Default | Purpose |
| --- | --- | --- | --- | --- |
| ID | string | Generated | UUID | Stable policy reference |
| Name | string | Yes | — | Display name |
| Description | string | No | Empty | Intended use |
| Algorithm | RateLimitAlgorithm | Yes | token_bucket | Only supported strategy initially |
| Limit | uint32 | Yes | 100 | Tokens replenished per interval |
| Interval | time.Duration | Yes | 1s | Time period for replenishment |
| Burst | uint32 | No | 0 | Extra tokens the bucket can hold |
| Scope | RateLimitScope | Yes | global | How to group clients |
| HeaderName | string | Only for per_header | Empty | HTTP field name such as X-Client-ID |
| IsEnabled | bool | No | true | Enables all attachments of this policy |
| CreatedAt | time.Time | Generated | Creation time | First saved |
| UpdatedAt | time.Time | Generated | Current time | Last saved |

## How the token bucket works

Each HTTP request or new TCP connection costs one token. Tokens refill continuously at Limit divided by Interval. Both values must be positive. A server inherits its pool's protocol.

With Limit 100, Interval 1s and Burst 20, the bucket holds up to 120 tokens. A full bucket can admit 120 requests immediately. After 100 ms without traffic, an empty bucket has 10 tokens available. Burst zero still allows 100 immediate requests from a full bucket. This is a sustained rate, not a strict rolling window.

| Scope | Bucket allocation |
| --- | --- |
| global | One per attachment for all clients |
| per_ip | One per client IP per attachment |
| per_header | One per distinct header value per attachment, HTTP only |

Only per_header accepts HeaderName. Use a trusted client identifier. If clients can invent values, they can obtain new allowances. Missing header behavior and limits on stored buckets remain runtime design decisions.

## Intended enforcement

1. Check the listener, then the selected pool. If either has no tokens, reject the traffic.
2. If the chosen server has no tokens, try another eligible member before forwarding. A full rate limit does not mean the server is unhealthy. Do not charge the listener or pool again for the same selection attempt.
3. If rate limits exclude all otherwise eligible members, return HTTP 429 or reject the new TCP connection. A pool with no healthy members is a separate availability failure.

The domain currently validates settings and protocol compatibility and calculates capacity. Live counters, server selection and rejection belong to the data plane.
