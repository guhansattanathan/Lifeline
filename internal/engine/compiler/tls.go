package compiler

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/control/keystore"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

// tlsPlans caches material only for the duration of compilation. Keep inbound
// signing identities separate from outbound trust and server name settings.
type tlsPlans struct {
	keys             *keystore.Keys
	certs            map[string]*domain.Certificate
	policies         map[string]domain.TLSPolicy
	clients, servers map[string]*tls.Config
	identities       map[string]tls.Certificate
}

func newTLSPlans(cfg *config.Snapshot, keys *keystore.Keys) *tlsPlans {
	t := &tlsPlans{keys: keys, certs: make(map[string]*domain.Certificate), policies: make(map[string]domain.TLSPolicy), clients: make(map[string]*tls.Config), servers: make(map[string]*tls.Config), identities: make(map[string]tls.Certificate)}
	for i := range cfg.Certificates {
		c := &cfg.Certificates[i]
		t.certs[c.ID] = c
	}
	for _, p := range cfg.TLSPolicies {
		t.policies[p.ID] = p
	}
	return t
}

func baseTLS(p domain.TLSPolicy) *tls.Config {
	return &tls.Config{MinVersion: uint16(p.MinVersion), MaxVersion: uint16(p.MaxVersion), CipherSuites: p.CipherSuites}
}

// A dialer must derive the host from the endpoint when ServerName is empty.
func (t *tlsPlans) client(id *string) (*tls.Config, error) {
	if id == nil {
		return baseTLS(domain.NewTLSPolicy()), nil
	}
	if c := t.clients[*id]; c != nil {
		return c, nil
	}
	p := t.policies[*id]
	c := baseTLS(p)
	c.ServerName = p.ServerName
	if len(p.TrustedCAIDs) > 0 {
		c.RootCAs = x509.NewCertPool()
		for _, ref := range p.TrustedCAIDs {
			// Validation checks each chain. Only the designated CA is a trust anchor.
			chain, err := domain.ParseCertificateChain(t.certs[ref].CertificatePEM)
			if err != nil {
				return nil, fmt.Errorf("trusted CA %q: %w", ref, err)
			}
			c.RootCAs.AddCert(chain[0])
		}
	}
	t.clients[*id] = c
	return c, nil
}

func (t *tlsPlans) server(id string) (*tls.Config, error) {
	if c := t.servers[id]; c != nil {
		return c, nil
	}
	if t.keys == nil {
		return nil, fmt.Errorf("TLS policy %q requires a keystore", id)
	}
	p := t.policies[id]
	c := baseTLS(p)
	for _, ref := range p.CertificateIDs {
		identity, ok := t.identities[ref]
		if !ok {
			var err error
			identity, err = t.keys.Identity(t.certs[ref])
			if err != nil {
				return nil, fmt.Errorf("certificate %q: %w", ref, err)
			}
			t.identities[ref] = identity
		}
		c.Certificates = append(c.Certificates, identity)
	}
	t.servers[id] = c
	return c, nil
}
