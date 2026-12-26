# HTTP routing policy

Each HTTP [listener](listener.md) can reference one [routing policy](../../internal/domain/routing_policy.go) by ID. Several listeners can share it. TCP listeners cannot attach one.

Each rule belongs to one policy. Editing a shared policy affects every listener using it. To reuse a rule independently, copy it with a new ID and the new parent PolicyID.

## Example

Listeners on ports 443 and 8080 share the Web policy.

| Priority | Conditions | Target pool |
| --- | --- | --- |
| 10 | Host api.example.com, path prefix /orders, method POST, header X-Version equal to 2 | Orders v2 |
| 20 | Path prefix /orders | Orders |

For the first rule, all four conditions must match. A GET to /orders/42 matches the second rule. A request to /help uses the receiving listener's default pool, which may differ between listeners.

## RoutingPolicy

| Property | Go type | Required | Default | Purpose |
| --- | --- | --- | --- | --- |
| ID | string | Generated | UUID | Shared listener reference |
| Name | string | Yes | — | Display name |
| Description | string | No | Empty | Intended use |
| Rules | []RoutingRule | No | Empty | Owned rules |
| IsEnabled | bool | No | true | Enables rule evaluation |
| CreatedAt | time.Time | Generated | Creation time | First saved |
| UpdatedAt | time.Time | Generated | Current time | Last saved |

## RoutingRule

| Property | Go type | Required | Default | Purpose |
| --- | --- | --- | --- | --- |
| ID | string | Generated | UUID | Identifies the rule |
| Name | string | Yes | — | Display name |
| PolicyID | string | Yes | Parent ID | Identifies the owning policy |
| Priority | uint32 | Unique within policy | 0 | Lower numbers run first |
| Host | string | Optional | Empty | Exact hostname, case insensitive |
| Path | string | Optional | Empty | Absolute request path without query |
| PathMatchType | PathMatchType | With path | exact | Exact or prefix |
| Method | string | Optional | Empty | Exact HTTP method, such as POST |
| Headers | map[string]string | Optional | Empty | Case-insensitive names and exact values |
| TargetPoolID | string | Yes | — | Destination HTTP [pool](backend_pool.md) |
| IsEnabled | bool | No | true | Enables this rule |

## Evaluation contract

Use NewRoutingPolicy and NewRoutingRule to apply defaults. Each rule needs at least one condition. Skip disabled rules and take the first matching rule in ascending priority order. If the policy is absent, disabled or has no match, use the listener's default pool. The pool's algorithm chooses a server.

The domain checks policy structure and listener references. Resolving pool IDs and matching live requests belong to later configuration and proxy work.
