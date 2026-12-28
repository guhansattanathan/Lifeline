package domain_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func TestTLSPolicy(t *testing.T) {
	p := domain.NewTLSPolicy()
	p.Name = "Web"
	if p.MinVersion != domain.TLS12 || p.MaxVersion != domain.TLS13 || p.Validate() != nil || p.ValidateForTermination() == nil {
		t.Fatal("unexpected defaults")
	}
	p.CertificateIDs = []string{"web"}
	p.CipherSuites = []uint16{tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256}
	if err := p.ValidateForTermination(); err != nil {
		t.Fatal(err)
	}
	p.CipherSuites = []uint16{tls.TLS_AES_128_GCM_SHA256}
	if p.Validate() == nil {
		t.Fatal("allowed custom TLS 1.3 suite")
	}
	p.CipherSuites = nil
	p.MinVersion, p.MaxVersion = domain.TLS13, domain.TLS12
	if p.Validate() == nil {
		t.Fatal("allowed inverted versions")
	}
}

func TestProbeTLSReference(t *testing.T) {
	p := domain.NewHealthCheckPolicy(domain.ProtocolHTTP)
	id := "web"
	p.Name, p.TLSPolicyID = "Probe", &id
	if p.Validate() == nil {
		t.Fatal("allowed TLS reference without TLS")
	}
	p.TLSEnabled = true
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestCertificateImport(t *testing.T) {
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, ca := range []bool{false, true} {
		x := &x509.Certificate{SerialNumber: big.NewInt(42), DNSNames: []string{"example.test"}, NotBefore: time.Unix(100, 0), NotAfter: time.Unix(200, 0), IsCA: ca, BasicConstraintsValid: true}
		der, err := x509.CreateCertificate(rand.Reader, x, x, pub, key)
		if err != nil {
			t.Fatal(err)
		}
		chain := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
		_, err = domain.NewCertificate("web", chain, "")
		if (err == nil) != ca {
			t.Fatalf("unexpected key requirement: %v", err)
		}
		if ca {
			continue
		}
		c, err := domain.NewCertificate("web", chain, "key-id")
		if err != nil || len(c.Domains) != 1 || c.Domains[0] != "example.test" || c.SerialNumber != "42" || !c.NotAfter.Equal(x.NotAfter) {
			t.Fatalf("metadata extraction failed: %v", err)
		}
		for _, bad := range []string{"", chain + "-----BEGIN PRIVATE KEY-----", chain + "-----BEGIN CERTIFICATE-----" + chain} {
			if _, err := domain.NewCertificate("web", bad, "key-id"); err == nil {
				t.Fatal("invalid chain accepted")
			}
		}
	}
}
