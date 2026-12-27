# TLS policy

New to TLS? Start with [TLS and certificate security in Lifeline](../concepts/tls-and-certificates.md).

A [TLSPolicy](../../internal/domain/tls_policy.go) describes how Lifeline establishes encrypted connections. Several resources can share a policy by ID.

- **Incoming traffic.** A [listener](listener.md) terminating TLS needs at least one [certificate](certificate.md). When several are available, the client's requested hostname (SNI) helps select one. Passthrough leaves this job to the backend.
- **Outgoing traffic.** A [pool](backend_pool.md) or [health check](health_check_policy.md) with TLS enabled needs to verify the remote server's identity. Its policy can specify a private certificate authority (CA) and the expected server name.

For example, a pool connects to 10.0.0.5 but the server certificate covers api.internal. Set ServerName to api.internal and reference the CA that signed the certificate. This keeps identity verification enabled.

## Properties

Use NewTLSPolicy for defaults. The management layer will generate IDs and timestamps.

| Property | Go type | Required | Default | Purpose |
| --- | --- | --- | --- | --- |
| ID | string | Generated | UUID | Stable policy reference |
| Name | string | Yes | — | Display name |
| Description | string | No | Empty | Intended use |
| CertificateIDs | []string | For termination | Empty | Server identities available to listeners |
| MinVersion | TLSVersion | Yes | TLS 1.2 | Lowest allowed version |
| MaxVersion | TLSVersion | Yes | TLS 1.3 | Highest allowed version |
| CipherSuites | []uint16 | No | Go defaults | Optional TLS 1.2 suite IDs |
| ServerName | string | No | Destination host | Expected identity on outgoing connections |
| TrustedCAIDs | []string | No | System trust store | References to trusted CA certificates |
| CreatedAt | time.Time | Generated | Creation time | First saved |
| UpdatedAt | time.Time | Generated | Current time | Last saved |

## Validation

Validate checks the name, version range, references and suite IDs. ValidateForTermination also requires a certificate reference. Leave suites unset to use [Go TLS defaults](https://pkg.go.dev/crypto/tls#Config). Go manages TLS 1.3 suites.

The future configuration loader must resolve references and check certificate roles. The engine must verify outgoing chains and server names even when no custom policy is selected. These models do not perform handshakes.
