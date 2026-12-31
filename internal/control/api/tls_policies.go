package api

import (
	"encoding/json"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/control/keystore"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func registerTLS(route registerRoute, keys *keystore.Keys) {
	certificateResource(keys).register(route, "/api/v1/certificates")
	tlsPolicyResource().register(route, "/api/v1/tls-policies")
}

func tlsFields(p *domain.TLSPolicy) fields {
	return fields{
		"name":            &p.Name,
		"description":     &p.Description,
		"certificate_ids": &p.CertificateIDs,
		"trusted_ca_ids":  &p.TrustedCAIDs,
		"cipher_suites":   &p.CipherSuites,
		"server_name":     &p.ServerName,
	}
}

func versionString(v domain.TLSVersion) string {
	if v == domain.TLS13 {
		return "1.3"
	}
	return "1.2"
}

func editTLS(p *domain.TLSPolicy, input patch) error {
	for name, dst := range map[string]*domain.TLSVersion{"min_version": &p.MinVersion, "max_version": &p.MaxVersion} {
		if raw, ok := input[name]; ok {
			var v string
			if json.Unmarshal(raw, &v) != nil {
				return invalidField("%s requires a TLS version string", name)
			}
			switch v {
			case "1.2":
				*dst = domain.TLS12
			case "1.3":
				*dst = domain.TLS13
			default:
				return invalidField("%s must be 1.2 or 1.3", name)
			}
			delete(input, name)
		}
	}
	if err := tlsFields(p).apply(input); err != nil {
		return err
	}
	if p.ServerName != "" && !domain.ValidHost(p.ServerName) {
		return invalidField("server_name requires a hostname or IP address")
	}
	if err := p.Validate(); err != nil {
		return invalidField("%s", err)
	}
	return nil
}

func certificateResource(keys *keystore.Keys) resource[domain.Certificate] {
	return resource[domain.Certificate]{
		items:  func(s *config.Snapshot) *[]domain.Certificate { return &s.Certificates },
		create: func(*config.Snapshot, patch) domain.Certificate { return domain.Certificate{} },
		metadata: func(c *domain.Certificate) (*string, *time.Time, *time.Time) {
			return &c.ID, &c.CreatedAt, &c.UpdatedAt
		},
		editable: certificateFields,
		enrich:   certificateDetails,
		decode:   func(c *domain.Certificate, input patch) error { return editCertificate(c, input, keys) },
	}
}

func tlsPolicyResource() resource[domain.TLSPolicy] {
	return resource[domain.TLSPolicy]{
		items:    func(s *config.Snapshot) *[]domain.TLSPolicy { return &s.TLSPolicies },
		create:   func(*config.Snapshot, patch) domain.TLSPolicy { return domain.NewTLSPolicy() },
		metadata: func(p *domain.TLSPolicy) (*string, *time.Time, *time.Time) { return &p.ID, &p.CreatedAt, &p.UpdatedAt },
		editable: tlsFields,
		decode:   editTLS,
		enrich: func(p *domain.TLSPolicy, f fields) {
			f["min_version"] = versionString(p.MinVersion)
			f["max_version"] = versionString(p.MaxVersion)
			if p.CertificateIDs == nil {
				f["certificate_ids"] = []string{}
			}
			if p.TrustedCAIDs == nil {
				f["trusted_ca_ids"] = []string{}
			}
			if p.CipherSuites == nil {
				f["cipher_suites"] = []uint16{}
			}
		},
	}
}
