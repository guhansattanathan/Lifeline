package domain

import (
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"strings"
	"time"
)

// Certificate stores a public chain and an opaque reference for server identities.
type Certificate struct {
	ID             string
	Name           string
	Description    string
	CertificatePEM string
	PrivateKeyRef  string `json:"-"`
	SealedKey      []byte `json:"-"`
	Domains        []string
	Issuer         string
	SerialNumber   string
	NotBefore      time.Time
	NotAfter       time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// NewCertificate parses public certificate blocks only. Parsing does not establish trust.
func NewCertificate(name, chain, keyRef string) (Certificate, error) {
	if strings.TrimSpace(name) == "" {
		return Certificate{}, fmt.Errorf("certificate requires a name")
	}
	certs, err := ParseCertificateChain(chain)
	if err != nil {
		return Certificate{}, err
	}
	leaf := certs[0]
	if !leaf.IsCA && strings.TrimSpace(keyRef) == "" {
		return Certificate{}, fmt.Errorf("server certificate requires a private key reference")
	}
	return Certificate{Name: name, CertificatePEM: chain, PrivateKeyRef: keyRef, Domains: leaf.DNSNames, Issuer: leaf.Issuer.String(), SerialNumber: leaf.SerialNumber.String(), NotBefore: leaf.NotBefore, NotAfter: leaf.NotAfter}, nil
}

// ParseCertificateChain parses public PEM blocks in order without establishing trust.
func ParseCertificateChain(chain string) ([]*x509.Certificate, error) {
	var certs []*x509.Certificate
	const begin = "-----BEGIN CERTIFICATE-----"
	const end = "-----END CERTIFICATE-----"
	for rest := strings.TrimSpace(chain); rest != ""; {
		body, tail, ok := strings.Cut(rest, end)
		if !ok || !strings.HasPrefix(body, begin) || strings.Contains(body[len(begin):], "-----BEGIN") {
			return nil, fmt.Errorf("expected a public certificate chain")
		}
		block, _ := pem.Decode([]byte(body + end))
		if block == nil || block.Type != "CERTIFICATE" || len(block.Headers) != 0 {
			return nil, fmt.Errorf("invalid certificate PEM")
		}
		parsed, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("invalid X.509 certificate: %w", err)
		}
		certs = append(certs, parsed)
		rest = strings.TrimSpace(tail)
	}
	if len(certs) == 0 {
		return nil, fmt.Errorf("empty certificate chain")
	}
	return certs, nil
}
