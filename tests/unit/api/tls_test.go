package api_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/cli"
	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/control/store/sqlite"
)

func identityPEM(t *testing.T, serial int64, ca bool) (string, string) {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	template := &x509.Certificate{Subject: pkix.Name{CommonName: "test.local"}, DNSNames: []string{"test.local"}, SerialNumber: big.NewInt(serial), NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), BasicConstraintsValid: true, IsCA: ca, KeyUsage: x509.KeyUsageDigitalSignature}
	if ca {
		template.KeyUsage = x509.KeyUsageCertSign
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	secret, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: secret}))
}

func TestCertificateAndTLSManagement(t *testing.T) {
	const certs = "/api/v1/certificates"
	const policies = "/api/v1/tls-policies"
	dir := t.TempDir()
	file := filepath.Join(dir, "tls.db")
	master := filepath.Join(dir, "tls.master")
	db, err := sqlite.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	m := config.NewManager(db)
	if err := m.Load(t.Context()); err != nil {
		t.Fatal(err)
	}
	keys, err := cli.TLSKeys(master, true)
	if err != nil {
		t.Fatal(err)
	}
	c := connectWithKeys(t, m, keys)
	leaf, key := identityPEM(t, 1, false)
	replacement, nextKey := identityPEM(t, 2, false)
	ca, _ := identityPEM(t, 3, true)
	payload := func(chain, secret string) string {
		return fmt.Sprintf(`{"name":"web","certificate_pem":%q,"private_key_pem":%q}`, chain, secret)
	}
	c.call("POST", certs, payload(leaf, key), 403)
	c.call("POST", certs, payload(leaf, nextKey), 422)
	c.call("POST", certs, fmt.Sprintf(`{"name":"web","certificate_pem":%q}`, leaf), 422)
	c.call("POST", certs, fmt.Sprintf(`{"name":"unsafe","certificate_pem":%q,"private_key_ref":%q}`, leaf, key), 422)
	c.call("POST", certs, payload(leaf+key, key), 422)
	c.call("POST", certs, payload(leaf+ca, key), 422)
	external := c.call("POST", certs, fmt.Sprintf(`{"name":"external","certificate_pem":%q,"private_key_ref":"vault/secret-1"}`, leaf), 201)
	identity := c.call("POST", certs, payload(leaf, key), 201)
	root := c.call("POST", certs, fmt.Sprintf(`{"name":"root","certificate_pem":%q}`, ca), 201)
	for _, endpoint := range []string{certs, identity, external} {
		body := c.call("GET", endpoint, "", 200)
		for _, secret := range []string{"private_key", "PRIVATE KEY", "vault/secret-1", "sealed_key", "local:"} {
			if strings.Contains(body, secret) {
				t.Fatal("private field returned", endpoint)
			}
		}
	}
	c.call("PATCH", identity, `{"issuer":"fake"}`, 422)
	c.call("PATCH", identity, fmt.Sprintf(`{"certificate_pem":%q}`, replacement), 422)
	c.call("PATCH", identity, payload(replacement, nextKey), 200)
	c.call("PATCH", identity, `{"description":"renewed"}`, 200)
	c.call("POST", policies, fmt.Sprintf(`{"name":"bad","certificate_ids":[%q]}`, path.Base(root)), 422)
	c.call("POST", policies, fmt.Sprintf(`{"name":"bad","trusted_ca_ids":[%q]}`, path.Base(identity)), 422)
	policy := c.call("POST", policies, fmt.Sprintf(`{"name":"edge","certificate_ids":[%q],"trusted_ca_ids":[%q]}`, path.Base(identity), path.Base(root)), 201)
	for _, bad := range []string{`{"min_version":"1.1"}`, `{"min_version":"1.3","max_version":"1.2"}`, `{"min_version":"1.3","cipher_suites":[49199]}`, `{"trusted_ca_ids":["unknown"]}`} {
		c.call("PATCH", policy, bad, 422)
	}
	c.call("PATCH", policy, `{"min_version":"1.3","server_name":"test.local"}`, 200)
	pool := c.call("POST", poolsPath, `{"name":"web","protocol":"http"}`, 201)
	listener := c.call("POST", "/api/v1/listeners", fmt.Sprintf(`{"name":"web","tls_mode":"termination","tls_policy_id":%q,"default_pool_id":%q,"protocol":"http","port":443}`, path.Base(policy), path.Base(pool)), 201)
	c.call("PATCH", policy, `{"certificate_ids":[]}`, 422)
	for _, endpoint := range []string{root, identity, policy} {
		c.call("DELETE", endpoint, "", 409)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	disk, err := os.ReadFile(file)
	if err != nil || bytes.Contains(disk, []byte("PRIVATE KEY")) || bytes.Contains(disk, []byte(strings.Split(nextKey, "\n")[1])) {
		t.Fatal("could not verify encrypted storage", err)
	}
	db2, err := sqlite.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer db2.Close()
	m = config.NewManager(db2)
	if err := m.Load(t.Context()); err != nil {
		t.Fatal(err)
	}
	keys, err = cli.TLSKeys(master, false)
	if err != nil {
		t.Fatal(err)
	}
	s, err := m.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range s.Certificates {
		if item.ID != path.Base(identity) {
			continue
		}
		found = true
		if item.SerialNumber != "2" || item.Description != "renewed" || len(item.SealedKey) == 0 {
			t.Fatal("renewal lost")
		}
		if _, err := keys.Identity(&item); err != nil {
			t.Fatal(err)
		}
		item.SealedKey[0] ^= 1
		if _, err := keys.Identity(&item); err == nil {
			t.Fatal("accepted corrupt key")
		}
	}
	if !found {
		t.Fatal("identity missing")
	}
	if _, err := cli.TLSKeys(filepath.Join(dir, "missing.master"), false); err == nil {
		t.Fatal("created a replacement for a missing master key")
	}
	reloaded, err := m.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range reloaded.Certificates {
		if item.ID == path.Base(identity) {
			if _, err := keys.Identity(&item); err != nil {
				t.Fatal("snapshot shared ciphertext with the manager")
			}
		}
	}
	c = connectWithKeys(t, m, keys)
	var saved struct {
		Min string   `json:"min_version"`
		IDs []string `json:"certificate_ids"`
	}
	if err := json.Unmarshal([]byte(c.call("GET", policy, "", 200)), &saved); err != nil || saved.Min != "1.3" || len(saved.IDs) != 1 || saved.IDs[0] != path.Base(identity) {
		t.Fatal("TLS policy lost")
	}
	for _, endpoint := range []string{listener, policy, root, identity, external} {
		c.call("DELETE", endpoint, "", 204)
		c.call("GET", endpoint, "", 404)
	}
	c.client.Jar = nil
	c.call("GET", certs, "", 401)
	c.call("GET", policies, "", 401)
}
