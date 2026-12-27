# Affinity policy

Session affinity lets a returning client reach the same eligible server. Each [backend pool](backend_pool.md) can reference one [AffinityPolicy](../../internal/domain/affinity_policy.go) through AffinityPolicyID. A missing reference or disabled policy means the pool uses its balancing algorithm directly.

Two pools can share the same policy while remembering different destinations for the same client. For example, a browser can return to Web A for the website and API B for orders. The listener and pool IDs do not belong in the policy.

## Properties

Use NewAffinityPolicy and supply a name. The management layer will assign IDs and timestamps.

| Property | Go type | Required | Default | Purpose |
| --- | --- | --- | --- | --- |
| ID | string | Generated | UUID | Stable reference shared by pools |
| Name | string | Yes | — | Display name |
| Description | string | No | Empty | Intended use |
| Type | AffinityType | Yes | source_ip | Identify a client by source IP or cookie |
| TTL | time.Duration | Yes | 30m | How long the association remains valid |
| CookieName | string | Cookie only | lifeline_session | Name of the affinity cookie |
| CookieSecure | bool | Cookie only | true | Restricts delivery to HTTPS in normal deployments |
| CookieHTTPOnly | bool | Cookie only | true | Prevents JavaScript from reading the cookie |
| CookieSameSite | SameSite | Cookie only | lax | Cross-site delivery rules |
| IsEnabled | bool | No | true | Enables affinity for referencing pools |
| CreatedAt | time.Time | Generated | Creation time | First saved |
| UpdatedAt | time.Time | Generated | Current time | Last saved |

## Choosing a mechanism

- **source_ip** works with TCP and HTTP. The engine remembers the selected server in memory. Clients sharing one public IP can share a destination. The separate IP Hash algorithm computes a destination directly from the IP.
- **cookie** requires HTTP access at L7. A browser can return the cookie even after changing networks. TCP passthrough cannot inspect it. Use client-facing HTTPS with CookieSecure, regardless of whether the pool uses TLS.

TTL must be positive. Cookie names must be valid HTTP cookie names. SameSite accepts strict, lax or none. Strict restricts delivery to same-site requests. Lax also permits certain cross-site navigations. None permits cross-site use and requires Secure. See [MDN's cookie attribute reference](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Set-Cookie).

## Intended traffic flow

1. Select the destination pool. Look up the association within that pool.
2. Reuse a valid association if its server remains eligible.
3. If the association is missing, expired or points to an unavailable server, run the pool algorithm and remember the new selection. If no server is eligible, affinity cannot override that decision.

For TCP, this applies to new connections. Existing connections cannot move between servers. Reassignment does not copy application session data or authenticate a user.

The domain validates settings and pool compatibility. Cookie handling, expiration, live mappings and failover belong to the future data plane.
