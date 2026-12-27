# Listener

A listener accepts client traffic on a local address and port. One Lifeline instance can run several listeners, each with its own settings. Multiple listeners can share a default [backend pool](backend_pool.md).

**Example.** A public website listens on port 443 with `BindAddress` set to `*`, `Protocol` set to `http`, and `TLSMode` set to `termination`. Both IPv4 and IPv6 clients can connect. Lifeline uses the selected TLS policy to decrypt requests, then sends them to the default web pool unless a routing rule selects another pool.

## Property reference

[Listener in Go](../../internal/domain/listener.go) defines the configuration. Start with `NewListener()` to apply defaults before setting user values. The management layer is responsible for generating IDs and timestamps. Validation and opening sockets are separate from this model.

| Property | Go type | Required | Default | Purpose |
| --- | --- | --- | --- | --- |
| `ID` | `string` | Generated | UUID | Identifies the listener across edits |
| `Name` | `string` | Yes | — | Display name |
| `Description` | `string` | No | Empty | Explains what the listener serves |
| `BindAddress` | `string` | No | `0.0.0.0` | Local addresses that accept traffic |
| `Port` | `uint16` | Yes | — | Incoming port from 1 to 65535 |
| `Protocol` | `Protocol` | Yes | — | `tcp` or `http` |
| `Mode()` | `ListenerMode` | Derived | — | Returns L4 or L7 from the protocol |
| `TLSMode` | `TLSMode` | No | `disabled` | How Lifeline handles encryption |
| `TLSPolicyID` | `*string` | For termination | `nil` | Selects a [TLS policy](tls_policy.md) |
| `DefaultPoolID` | `string` | Yes | — | Destination for TCP or unmatched HTTP traffic |
| `RoutingPolicyID` | `*string` | HTTP only, optional | `nil` | Shared [routing policy](routing_policy.md) evaluated before the default pool |
| `RateLimitPolicyID` | `*string` | No | `nil` | Selects an optional [rate limit policy](rate_limit_policy.md) |
| `MaxConnections` | `uint32` | No | `0` (unlimited) | Caps simultaneous client connections |
| `IdleTimeout` | `time.Duration` | No | 60 seconds | How long an inactive connection can stay open |
| `IsEnabled` | `bool` | No | `true` | Whether to accept new traffic |
| `CreatedAt` | `time.Time` | Generated | Creation time | When the listener was created |
| `UpdatedAt` | `time.Time` | Generated | Current time | When the listener was last saved |

## Protocol, mode and TLS

`Mode()` derives the layer so users cannot save conflicting settings. The dashboard can still ask for the layer first and filter the protocol choices. L4 selects a backend per TCP connection. L7 can select one per HTTP request.

| Stored protocol | TLS mode | Derived layer | What happens |
| --- | --- | --- | --- |
| `tcp` | `disabled` | L4 | Forward a byte stream without TLS processing |
| `tcp` | `passthrough` | L4 | Forward encrypted traffic for the backend to decrypt |
| `tcp` | `termination` | L4 | Decrypt traffic and forward the byte stream |
| `http` | `disabled` | L7 | Process plain HTTP requests |
| `http` | `termination` | L7 | Accept HTTPS and process decrypted HTTP requests |

HTTPS is a dashboard label for HTTP with TLS termination. Termination requires a TLS policy, which specifies certificates, supported TLS versions and cipher settings. Passthrough prevents Lifeline from reading HTTP paths or headers, so it only works at L4.

## Bind address

`BindAddress` selects local addresses on the Lifeline host. IPv4 uses 32-bit addresses. IPv6 uses 128 bits to accommodate many more devices.

| Stored value | Intended behavior |
| --- | --- |
| `0.0.0.0` (default) | All local IPv4 addresses |
| `::` | All local IPv6 addresses only |
| `*` | Both families on all interfaces (dual stack) |
| `127.0.0.1` or `::1` | Local clients only via IPv4 or IPv6 respectively |
| `192.168.1.10` or `2001:db8::1` | One specific address assigned to the host |

Store IPv6 without brackets because the port is separate. For dual stack, the engine should open separate `tcp4` and `tcp6` sockets on the same port and report failure if either cannot bind.

Active bindings must not overlap. For example, `0.0.0.0` and `::` can share port 443 because they cover different families. A listener using `*` on port 443 conflicts with either one.

## Connection limits

`MaxConnections` applies to the whole listener. With a limit of 100 and 70 active IPv4 connections, a dual-stack listener has room for 30 more connections across both families. A rate limit policy separately controls how quickly new traffic arrives.

`IdleTimeout` limits inactivity. The precise rules for measuring inactivity in TCP and HTTP remain open for the proxy design.

## Related domains

| Setting or measurement | Owner |
| --- | --- |
| Balancing algorithm, health checks and session affinity | Backend pool |
| Server weight | Backend server |
| Hostname and path matching | Routing rule |
| Certificates and encryption settings | Certificate and TLS policy |
| Current active connection count | Runtime state |
| Requests per second | Observability |
