# Certificate

For a walkthrough of keys, trust and renewal, see [TLS and certificate security in Lifeline](../concepts/tls-and-certificates.md).

A [Certificate](../../internal/domain/certificate.go) holds a public certificate chain. A [TLS policy](tls_policy.md) can reference it by ID. The matching private key proves control of a server identity and must stay secret.

## Properties

| Property | Go type | Required | Default | Purpose |
| --- | --- | --- | --- | --- |
| ID | string | Generated | UUID | Stable certificate reference |
| Name | string | Yes | — | Display name |
| Description | string | No | Empty | Intended use |
| CertificatePEM | string | Yes | — | Public PEM blocks, server certificate first, then intermediates |
| PrivateKeyRef | string | Server identity | Empty for trust anchors | Opaque identifier for a separately stored key |
| Domains | []string | Extracted | DNS names | Names covered by the first certificate |
| Issuer | string | Extracted | Issuer name | Who issued the certificate |
| SerialNumber | string | Extracted | Decimal string | Issuer-assigned identifier |
| NotBefore | time.Time | Extracted | Validity start | Earliest valid time |
| NotAfter | time.Time | Extracted | Expiration | Last valid time |
| CreatedAt | time.Time | Generated | Creation time | First saved |
| UpdatedAt | time.Time | Generated | Current time | Last saved |

## Manual import

NewCertificate parses all public blocks with [Go's X.509 library](https://pkg.go.dev/crypto/x509#ParseCertificate) and reads metadata from the first. A server identity needs a key reference. Importing a CA for trust requires only the public certificate. Private keys do not belong in either the public PEM field or the reference string.

Parsing alone does not establish trust. Before activation, the upload and configuration layers must check validity dates, certificate roles, the chain and the matching server key. The planned key store will encrypt private keys in SQLite with a master key kept outside the database. The management API must never return key material. Key storage, uploads and renewal are not implemented in the domain layer.
