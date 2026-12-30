// Package keystore protects locally imported TLS identities.
package keystore

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/tls"
	"encoding/pem"
	"errors"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

type Keys struct{ aead cipher.AEAD }

func New(master [32]byte) (*Keys, error) {
	block, err := aes.NewCipher(master[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return &Keys{aead}, nil
}

// Seal binds one matching PEM key to this certificate record. Its stable ID
// allows renewal with the same key without copying keys between identities.
func (k *Keys) Seal(c *domain.Certificate, key []byte) error {
	key = bytes.TrimSpace(key)
	block, rest := pem.Decode(key)
	if block == nil || len(rest) != 0 || len(block.Headers) != 0 || !bytes.HasPrefix(key, []byte("-----BEGIN "+block.Type+"-----")) || bytes.Count(key, []byte("-----BEGIN")) != 1 {
		return errors.New("expected a single unencrypted PEM key")
	}
	switch block.Type {
	case "PRIVATE KEY", "RSA PRIVATE KEY", "EC PRIVATE KEY":
	default:
		return errors.New("unsupported PEM key")
	}
	if _, err := tls.X509KeyPair([]byte(c.CertificatePEM), key); err != nil {
		return errors.New("invalid or mismatched private key")
	}
	c.SealedKey = k.aead.Seal(nil, nil, key, []byte(c.ID))
	c.PrivateKeyRef = "local:" + c.ID
	return nil
}

// Identity authenticates the ciphertext and checks the key against the current chain.
func (k *Keys) Identity(c *domain.Certificate) (tls.Certificate, error) {
	if c.PrivateKeyRef != "local:"+c.ID || len(c.SealedKey) < k.aead.Overhead() {
		return tls.Certificate{}, errors.New("missing local key")
	}
	key, err := k.aead.Open(nil, nil, c.SealedKey, []byte(c.ID))
	if err != nil {
		return tls.Certificate{}, errors.New("cannot unlock certificate key")
	}
	defer clear(key)
	return tls.X509KeyPair([]byte(c.CertificatePEM), key)
}
