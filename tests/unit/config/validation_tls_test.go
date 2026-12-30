package config_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func testCertificate(t *testing.T, id string, ca bool, edit func(*x509.Certificate)) domain.Certificate {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: id}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), BasicConstraintsValid: true, IsCA: ca, KeyUsage: x509.KeyUsageDigitalSignature}
	ref := "key-ref"
	if ca {
		tmpl.KeyUsage = x509.KeyUsageCertSign
		ref = ""
	}
	if edit != nil {
		edit(tmpl)
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	chain := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	c, err := domain.NewCertificate(id, string(chain), ref)
	if err != nil {
		t.Fatal(err)
	}
	c.ID = id
	return c
}

func tlsSnapshot(t *testing.T) config.Snapshot {
	t.Helper()
	p := domain.NewTLSPolicy()
	p.ID, p.Name = "edge", "Edge"
	p.CertificateIDs = []string{"web"}
	p.TrustedCAIDs = []string{"root"}
	return config.Snapshot{Settings: domain.NewGlobalSettings(), TLSPolicies: []domain.TLSPolicy{p}, Certificates: []domain.Certificate{testCertificate(t, "web", false, nil), testCertificate(t, "root", true, nil)}}
}

func TestTLSSharedCertificates(t *testing.T) {
	s := tlsSnapshot(t)
	other := s.TLSPolicies[0]
	other.ID = "shared"
	s.TLSPolicies = append(s.TLSPolicies, other)
	if err := config.Validate(&s); err != nil {
		t.Fatal(err)
	}
	s.TLSPolicies[1].CertificateIDs = nil
	s.TLSPolicies[1].TrustedCAIDs = []string{"web"}
	if err := config.Validate(&s); !errors.Is(err, config.ErrInvalidConfiguration) {
		t.Fatalf("conflicting roles across policies: %v", err)
	}
}

func TestInvalidTLSRelationships(t *testing.T) {
	base := tlsSnapshot(t)
	for _, tc := range []struct {
		name string
		edit func(*config.Snapshot)
		want string
	}{
		{"unknown identity", func(s *config.Snapshot) {
			s.TLSPolicies[0].CertificateIDs = append(s.TLSPolicies[0].CertificateIDs, "missing")
		}, "missing"},
		{"unknown CA", func(s *config.Snapshot) { s.TLSPolicies[0].TrustedCAIDs = []string{"absent"} }, "absent"},
		{"CA as identity", func(s *config.Snapshot) { s.TLSPolicies[0].CertificateIDs = []string{"root"} }, "server identity"},
		{"identity as CA", func(s *config.Snapshot) {
			s.TLSPolicies[0].CertificateIDs = nil
			s.TLSPolicies[0].TrustedCAIDs = []string{"web"}
		}, "trusted CA"},
		{"missing key", func(s *config.Snapshot) { s.Certificates[0].PrivateKeyRef = " " }, "private key"},
		{"CA key", func(s *config.Snapshot) { s.Certificates[1].PrivateKeyRef = "secret-ref" }, "private key"},
		{"duplicate reference", func(s *config.Snapshot) { s.TLSPolicies[0].TrustedCAIDs = []string{"root", "root"} }, "unique"},
		{"unused invalid policy", func(s *config.Snapshot) { s.TLSPolicies[0].MaxVersion = 0 }, "version"},
		{"bad PEM", func(s *config.Snapshot) { s.Certificates[0].CertificatePEM = "invalid" }, "web"},
		{"unrelated issuer", func(s *config.Snapshot) { s.Certificates[0].CertificatePEM += s.Certificates[1].CertificatePEM }, "issuer"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := base.Clone()
			tc.edit(s)
			err := config.Validate(s)
			if !errors.Is(err, config.ErrInvalidConfiguration) || !strings.Contains(err.Error(), "edge") || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "secret-ref") {
				t.Fatalf("expected policy error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestTLSCertificateUsageAndDates(t *testing.T) {
	for name, edit := range map[string]func(*x509.Certificate){
		"expired":     func(c *x509.Certificate) { c.NotAfter = time.Now().Add(-time.Minute) },
		"future":      func(c *x509.Certificate) { c.NotBefore = time.Now().Add(time.Minute) },
		"client only": func(c *x509.Certificate) { c.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth} },
		"no signing":  func(c *x509.Certificate) { c.KeyUsage = x509.KeyUsageKeyEncipherment },
	} {
		t.Run(name, func(t *testing.T) {
			s := tlsSnapshot(t)
			cert := testCertificate(t, "web", false, edit)
			// Keep the original valid metadata to ensure validation reads the PEM.
			s.Certificates[0].CertificatePEM = cert.CertificatePEM
			if err := config.Validate(&s); !errors.Is(err, config.ErrInvalidConfiguration) || !strings.Contains(err.Error(), "web") {
				t.Fatalf("expected invalid server identity, got %v", err)
			}
		})
	}
}
