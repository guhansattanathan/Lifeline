# TLS and certificate security in Lifeline

Imagine a browser asking for `https://shop.example.com/orders`. Lifeline receives the request and forwards it to an API at `10.0.0.5`. Who can read the order, and how does each side know it reached the right server?

## Start with the two connections

HTTPS is HTTP carried over Transport Layer Security (TLS). When Lifeline terminates HTTPS and uses HTTPS upstream, it plays two roles.

```text
Browser  ─── TLS session A ───►  Lifeline  ─── TLS session B ───►  API
client                          server | client                  server
checks shop.example.com                 checks api.internal
```

The browser verifies Lifeline's identity. Lifeline separately verifies the API's identity. The two sessions use different keys. Lifeline can read the request between them, which is how it can route by path or header. Keep sensitive headers and request bodies out of logs.

| Configuration | Where encryption ends | Can Lifeline read HTTP? |
| --- | --- | --- |
| HTTPS listener, plain HTTP pool | At Lifeline. The second connection carries plaintext. | Yes |
| HTTPS listener, HTTPS pool | At Lifeline, then again at the API under a new session | Yes |
| TCP listener with TLS passthrough | At the API. Lifeline relays encrypted bytes over two TCP connections. | No |

For passthrough, leave pool TLS off. The client already started TLS with the API. For termination, decide how to protect the second connection independently. A private IP says where traffic can be routed. It provides no encryption.

## What TLS protects

- **Confidentiality** keeps someone observing the network from reading the order.
- **Integrity** lets the receiver detect changes to protected data.
- **Authentication** lets the client verify which server it reached.

Ordinary HTTPS still needs application login and authorization to decide who can view an order. Mutual TLS (mTLS) additionally asks the client to prove its identity with a certificate. Lifeline's current models do not configure mTLS.

## What happens during a handshake?

A simplified first connection using [TLS 1.3](https://www.rfc-editor.org/rfc/rfc8446.html#section-2) works like this.

1. The browser proposes supported TLS versions and encryption options. It usually sends the requested hostname using **Server Name Indication (SNI)**. This lets one listener choose among several certificates before it can read an HTTP request.
2. The server selects compatible settings. Both sides exchange public information that lets them derive shared session keys.
3. The server sends its public certificate chain and signs handshake data with its private key. The browser checks the signature, certificate chain, validity and requested name.
4. Both sides confirm the handshake. They use session keys to protect the HTTP traffic. The server's private key stays on the server.

SNI helps select a certificate. Verification establishes whether the client should trust it. An HTTP routing rule for `/orders` operates later.

## Certificates, keys and trust

An **X.509 certificate** binds a public key to an identity. A **certificate authority (CA)** signs certificates. The client starts with a set of authorities it already trusts, called its trust store.

```text
Root CA                  Already trusted by the client
  └── Intermediate CA    Signed by the root
        └── Leaf         Server certificate for shop.example.com
```

The server normally sends the leaf first, followed by intermediates. Sending a root cannot make the client trust it. For an internal API, Lifeline may need the organization's private CA certificate. It never needs the CA's private signing key to verify that API.

**PEM** is a text encoding. A file ending in .pem can contain public certificates or secret keys. Encoding alone provides no secrecy. Lifeline's [Certificate](../domain/certificate.md) stores public certificate blocks in CertificatePEM and an opaque key identifier in PrivateKeyRef.

### What the client verifies

| Check | What could go wrong |
| --- | --- |
| Trust chain and intended use | Missing intermediate, unknown CA or certificate unsuitable for server authentication |
| Validity period | Certificate expired, not valid yet or system clock incorrect |
| Subject Alternative Name (SAN) | Certificate covers api.internal but the client expects a different name |
| Proof of key ownership | The server cannot produce a valid signature with the corresponding private key |

Go checks DNS names and IP addresses against different SAN entries. A DNS certificate for `api.internal` does not automatically cover `10.0.0.5`. Lifeline's Domains field lists DNS names only. See [Go hostname verification](https://pkg.go.dev/crypto/x509#Certificate.VerifyHostname).

## Mapping the example to Lifeline

| Resource | Setting | Why |
| --- | --- | --- |
| Listener on 443 | HTTP with TLS termination | Read the HTTP path and apply routing rules |
| Listener TLS policy | CertificateIDs includes the shop certificate | Present the shop identity to browsers |
| API pool | HTTP with TLSEnabled true | Start a second TLS session |
| Pool TLS policy | ServerName set to api.internal | Dial 10.0.0.5 while verifying the expected DNS identity |
| Pool TLS policy | TrustedCAIDs includes the internal CA | Trust the issuer of the API certificate |
| HTTPS health probe | Enable probe TLS and use a policy matching the probe endpoint | Verify the health endpoint independently |

If verification fails, check the expected name, issuer, intermediate chain and clock. Keep verification enabled. A parsed certificate or a successful TCP connection alone proves very little about identity.

### Versions and cipher suites

The [TLS policy](../domain/tls_policy.md) defaults to TLS 1.2 through 1.3 for compatibility. Prefer TLS 1.3 when all peers support it. A cipher suite specifies cryptographic algorithms used to protect traffic. Leave CipherSuites unset unless a specific compatibility requirement calls for a change. [Go's TLS configuration](https://pkg.go.dev/crypto/tls#Config) lets applications select TLS 1.2 suites and manages TLS 1.3 suites internally.

## From manual upload to renewal

1. Generate a key pair in a protected environment. A certificate signing request (CSR) contains the public key and requested identities. Send the CSR to the CA and keep the private key secret.
2. Obtain the signed certificate and intermediate chain. For TLS termination, supply the public chain and matching private key separately through a protected management channel.
3. Before activation, check the key pair, names, dates and chain. Restrict key access and exclude secrets from API responses, logs and source control.
4. Monitor NotAfter. Renew early, validate the replacement, then test new connections for every affected hostname. Remember that several policies may reference the same certificate.
5. If a key may have leaked, replace the key pair, obtain and deploy a replacement certificate, and request revocation of the old certificate from its issuer. Routine expiration monitoring cannot detect a stolen key.

**Implementation status.** Lifeline currently parses public PEM blocks, extracts metadata and validates policy settings. Uploads, key matching, encrypted storage, live handshakes and renewal remain future work. The planned SQLite design stores encrypted private keys separately from their master key. A key reference alone does not encrypt anything.

For deeper reading, see OWASP's [TLS guidance](https://cheatsheetseries.owasp.org/cheatsheets/Transport_Layer_Security_Cheat_Sheet.html) and [key management guidance](https://cheatsheetseries.owasp.org/cheatsheets/Key_Management_Cheat_Sheet.html).
