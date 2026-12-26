# Listener

A listener accepts client traffic on a local address and port. Multiple listeners can share a default backend pool. Active bindings must not overlap.

## Protocol and TLS

The dashboard can filter protocols by layer. Go derives the layer from the stored protocol so the two cannot disagree.

| Protocol | Mode | TLS options |
| --- | --- | --- |
| TCP | L4 | Disabled, passthrough, termination |
| HTTP | L7 | Disabled, termination (displayed as HTTPS) |

Termination requires a TLS policy. Passthrough leaves decryption to the backend.

## Bind address

| BindAddress | Intended behavior |
| --- | --- |
| 0.0.0.0 (default) | All local IPv4 addresses |
| :: | All local IPv6 addresses only |
| * | Both families on all interfaces |
| 127.0.0.1 or ::1 | Local clients only, in the selected family |

A specific local IP is also valid. Store IPv6 without brackets because Port is separate. For dual stack, the engine should open separate tcp4 and tcp6 sockets on the same port and report failure if either cannot bind. Both share one connection limit. A dual-stack wildcard conflicts with any other binding on that port.

## Configuration

NewListener starts enabled with IPv4 wildcard binding, TLS disabled, a 60-second idle timeout and unlimited connections (MaxConnections zero). Supply a name, port from 1 through 65535, protocol and default pool ID. Description and rate limit policy ID are optional.

The management layer assigns the UUID and creation and update timestamps. Validation and opening sockets are separate from this model.
