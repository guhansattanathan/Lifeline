package config

import (
	"bytes"
	"crypto/x509"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func validateTLS(cfg *Snapshot) error {
	certs := make(map[string]*domain.Certificate, len(cfg.Certificates))
	for i := range cfg.Certificates {
		c := &cfg.Certificates[i]
		certs[c.ID] = c
	}
	now := time.Now()
	// Shared chains only need parsing once, but their role must match every use.
	checked := make(map[string]bool)
	check := func(id string, wantCA bool) error {
		c := certs[id]
		if c == nil {
			return fmt.Errorf("certificate %q not found", id)
		}
		if ca, ok := checked[id]; ok {
			if ca != wantCA {
				return fmt.Errorf("certificate %q cannot be both a server identity and a trusted CA", id)
			}
			return nil
		}
		if err := ValidateCertificateRole(c, wantCA, now); err != nil {
			return fmt.Errorf("certificate %q: %w", id, err)
		}
		checked[id] = wantCA
		return nil
	}
	for _, p := range cfg.TLSPolicies {
		if err := p.Validate(); err != nil {
			return fmt.Errorf("TLS policy %q: %w", p.ID, err)
		}
		for _, id := range p.CertificateIDs {
			if err := check(id, false); err != nil {
				return fmt.Errorf("TLS policy %q: server identity: %w", p.ID, err)
			}
		}
		for _, id := range p.TrustedCAIDs {
			if err := check(id, true); err != nil {
				return fmt.Errorf("TLS policy %q: trusted CA: %w", p.ID, err)
			}
		}
	}
	return nil
}

// ValidateCertificateRole checks the supplied links only. The last issuer need not be a trusted root.
func ValidateCertificateRole(c *domain.Certificate, wantCA bool, now time.Time) error {
	chain, err := domain.ParseCertificateChain(c.CertificatePEM)
	if err != nil {
		return err
	}
	leaf := chain[0]
	if leaf.IsCA != wantCA {
		return fmt.Errorf("incorrect certificate role")
	}
	if wantCA {
		if c.PrivateKeyRef != "" {
			return fmt.Errorf("trusted CA must not reference a private key")
		}
		if leaf.KeyUsage != 0 && leaf.KeyUsage&x509.KeyUsageCertSign == 0 {
			return fmt.Errorf("CA cannot sign certificates")
		}
	} else {
		if strings.TrimSpace(c.PrivateKeyRef) == "" {
			return fmt.Errorf("missing private key reference")
		}
		if leaf.KeyUsage != 0 && leaf.KeyUsage&x509.KeyUsageDigitalSignature == 0 {
			return fmt.Errorf("server identity cannot sign handshake data")
		}
	}
	for i, cert := range chain {
		if now.Before(cert.NotBefore) {
			return fmt.Errorf("chain entry %d is not yet valid", i)
		}
		if now.After(cert.NotAfter) {
			return fmt.Errorf("chain entry %d has expired", i)
		}
		if (len(cert.ExtKeyUsage) > 0 || len(cert.UnknownExtKeyUsage) > 0) && !slices.Contains(cert.ExtKeyUsage, x509.ExtKeyUsageAny) && !slices.Contains(cert.ExtKeyUsage, x509.ExtKeyUsageServerAuth) {
			return fmt.Errorf("chain entry %d does not permit server authentication", i)
		}
		if i > 0 {
			child := chain[i-1]
			if !bytes.Equal(child.RawIssuer, cert.RawSubject) || child.CheckSignatureFrom(cert) != nil {
				return fmt.Errorf("chain entry %d is not the issuer of the preceding certificate", i)
			}
		}
	}
	return nil
}
