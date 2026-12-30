package api

import (
	"regexp"
	"strings"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/control/keystore"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func certificateFields(c *domain.Certificate) fields {
	return fields{"name": &c.Name, "description": &c.Description, "certificate_pem": &c.CertificatePEM}
}

func certificateDetails(c *domain.Certificate, f fields) {
	f["domains"] = c.Domains
	f["issuer"] = c.Issuer
	f["serial_number"] = c.SerialNumber
	f["not_before"] = c.NotBefore
	f["not_after"] = c.NotAfter
	f["is_ca"] = c.PrivateKeyRef == ""
}

// Keep external identifiers distinct from managed keys and reject inline PEM.
var externalKeyRef = regexp.MustCompile(`^[a-zA-Z0-9_./:@-]{1,256}$`)

func editCertificate(c *domain.Certificate, input patch, keys *keystore.Keys) error {
	var key string
	f := certificateFields(c)
	f["private_key_ref"] = &c.PrivateKeyRef
	f["private_key_pem"] = &key
	if err := f.apply(input); err != nil {
		return err
	}
	if strings.Contains(c.Name, "-----BEGIN") || strings.Contains(c.Description, "-----BEGIN") {
		return invalidField("PEM blocks must be supplied in dedicated fields")
	}
	if input["private_key_ref"] != nil {
		if input["private_key_pem"] != nil {
			return invalidField("supply a key or a reference, not both")
		}
		if !externalKeyRef.MatchString(c.PrivateKeyRef) || strings.HasPrefix(c.PrivateKeyRef, "local:") || strings.Contains(c.PrivateKeyRef, "-----BEGIN") {
			return invalidField("invalid external key reference")
		}
		c.SealedKey = nil
	}
	if input["private_key_pem"] != nil {
		if keys == nil {
			return invalidField("local key storage is unavailable")
		}
		raw := []byte(key)
		defer clear(raw)
		if err := keys.Seal(c, raw); err != nil {
			return invalidField("expected one matching unencrypted PEM private key")
		}
	} else if len(c.SealedKey) > 0 && input["certificate_pem"] != nil {
		if keys == nil {
			return invalidField("local key storage is unavailable")
		}
		if _, err := keys.Identity(c); err != nil {
			return invalidField("replacement certificate requires a matching key")
		}
	}
	parsed, err := domain.NewCertificate(c.Name, c.CertificatePEM, c.PrivateKeyRef)
	if err != nil {
		return invalidField("provide a name, public PEM chain and a key or key reference for server identities")
	}
	if err := config.ValidateCertificateRole(&parsed, parsed.PrivateKeyRef == "", time.Now()); err != nil {
		return invalidField("invalid certificate role, chain, usage or validity period")
	}
	parsed.ID, parsed.Description, parsed.SealedKey = c.ID, c.Description, c.SealedKey
	parsed.CreatedAt, parsed.UpdatedAt = c.CreatedAt, c.UpdatedAt
	*c = parsed
	return nil
}
