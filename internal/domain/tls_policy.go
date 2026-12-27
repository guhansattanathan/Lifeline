package domain

import (
	"crypto/tls"
	"fmt"
	"slices"
	"strings"
	"time"
)

type TLSVersion uint16

const (
	TLS12 TLSVersion = tls.VersionTLS12
	TLS13 TLSVersion = tls.VersionTLS13
)

// TLSPolicy groups handshake settings and public certificate references.
type TLSPolicy struct {
	ID             string
	Name           string
	Description    string
	CertificateIDs []string
	MinVersion     TLSVersion
	MaxVersion     TLSVersion
	CipherSuites   []uint16
	ServerName     string
	TrustedCAIDs   []string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func NewTLSPolicy() TLSPolicy {
	return TLSPolicy{MinVersion: TLS12, MaxVersion: TLS13}
}

// Validate checks settings shared by listeners and outbound clients.
func (p TLSPolicy) Validate() error {
	if strings.TrimSpace(p.Name) == "" {
		return fmt.Errorf("TLS policy requires a name")
	}
	if p.MinVersion < TLS12 || p.MaxVersion > TLS13 || p.MinVersion > p.MaxVersion {
		return fmt.Errorf("invalid TLS version range")
	}
	for _, ids := range [][]string{p.CertificateIDs, p.TrustedCAIDs} {
		seen := map[string]bool{}
		for _, id := range ids {
			if strings.TrimSpace(id) == "" || seen[id] {
				return fmt.Errorf("certificate references must be nonempty and unique within each list")
			}
			seen[id] = true
		}
	}
	if p.MinVersion == TLS13 && len(p.CipherSuites) > 0 {
		return fmt.Errorf("TLS 1.3 suites are managed by Go")
	}
	for _, id := range p.CipherSuites {
		if !slices.ContainsFunc(tls.CipherSuites(), func(s *tls.CipherSuite) bool {
			return s.ID == id && slices.Contains(s.SupportedVersions, tls.VersionTLS12)
		}) {
			return fmt.Errorf("unsupported TLS 1.2 cipher suite %#x", id)
		}
	}
	return nil
}

// ValidateForTermination additionally requires a server identity.
func (p TLSPolicy) ValidateForTermination() error {
	if err := p.Validate(); err != nil {
		return err
	}
	if len(p.CertificateIDs) == 0 {
		return fmt.Errorf("TLS termination requires a certificate")
	}
	return nil
}
