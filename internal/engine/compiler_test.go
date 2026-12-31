package engine

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/keystore"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func TestCompiledLinks(t *testing.T) {
	cfg := testSnapshot()
	p := &cfg.Pools[0]
	check := domain.NewHealthCheckPolicy(domain.ProtocolHTTP)
	port := uint16(9999)
	check.ID, check.Name, check.Port = "hc", "health", &port
	cfg.HealthCheckPolicies = []domain.HealthCheckPolicy{check}
	p.HealthCheckPolicyID = &check.ID
	limit := domain.NewRateLimitPolicy()
	limit.ID, limit.Name = "limit", "limit"
	cfg.RateLimitPolicies = []domain.RateLimitPolicy{limit}
	cfg.Settings.DefaultRateLimitPolicyID = &limit.ID
	cfg.Listeners[0].RateLimitPolicyID = &limit.ID
	p.Servers[0].RateLimitPolicyID = &limit.ID
	backup := p.Servers[0]
	backup.ID, backup.IsBackup = "backup", true
	p.Servers = append(p.Servers, backup)
	a := domain.NewAffinityPolicy()
	a.ID, a.Name, a.IsEnabled = "sticky", "sticky", false
	cfg.AffinityPolicies = []domain.AffinityPolicy{a}
	p.AffinityPolicyID = &a.ID
	other := domain.NewBackendPool()
	other.ID, other.Protocol = "other", domain.ProtocolHTTP
	cfg.Pools = append(cfg.Pools, other)
	policy := domain.NewRoutingPolicy()
	policy.ID, policy.Name = "route", "route"
	for i, id := range []string{"last", "first", "skip"} {
		rule := domain.NewRoutingRule(policy.ID)
		rule.ID, rule.Name, rule.Priority = id, id, uint32(3-i)
		rule.IsEnabled = id != "skip"
		rule.Host = "EXAMPLE.org"
		rule.Headers["X-User"] = "CaseSensitive"
		rule.TargetPoolID = "other"
		policy.Rules = append(policy.Rules, rule)
	}
	cfg.RoutingPolicies = []domain.RoutingPolicy{policy}
	cfg.Listeners[0].RoutingPolicyID = &policy.ID
	out, err := New().compile(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	l := out.Listeners[0]
	pool := l.Default
	if pool != &out.Pools[0] || l.Network != "tcp" || l.Endpoint != ":80" {
		t.Fatal(l)
	}
	if pool.Limit != nil || pool.Affinity != nil || l.Limit == nil || pool.Servers[0].Limit != l.Limit {
		t.Fatal("incorrect policy attachment")
	}
	if len(pool.Primary) != 1 || len(pool.Backup) != 1 || pool.Backup[0].ID != "backup" || pool.Primary[0].Endpoint != "[::1]:8080" || pool.Primary[0].ProbeEndpoint != "[::1]:9999" {
		t.Fatal(pool.Servers)
	}
	policy.Rules[1].Headers["X-User"] = "changed"
	if len(l.Routes) != 2 || l.Routes[0].ID != "first" || l.Routes[1].ID != "last" || l.Routes[0].Target != &out.Pools[1] || l.Routes[0].Host != "example.org" || l.Routes[0].Headers["x-user"] != "CaseSensitive" {
		t.Fatal(l.Routes)
	}
}

func TestFailedCompilationKeepsGeneration(t *testing.T) {
	r := New()
	stage(t, r, "previous").Activate()
	for _, cfg := range []string{"reference", "address", "algorithm"} {
		input := testSnapshot()
		switch cfg {
		case "reference":
			input.Listeners[0].DefaultPoolID = "missing"
		case "address":
			input.Pools[0].Servers[0].Address = "host:80"
		case "algorithm":
			input.Pools[0].Algorithm = "missing"
		}
		if p, err := r.Prepare(t.Context(), input); err == nil || p != nil {
			t.Fatal(cfg, p, err)
		}
	}
	report, err := r.Report(t.Context())
	if err != nil || report.Status.InstanceName != "previous" {
		t.Fatal(report, err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := r.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestCompileTLS(t *testing.T) {
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), DNSNames: []string{"example.org"}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	cert := domain.Certificate{ID: "leaf", CertificatePEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))}
	keys, err := keystore.New([32]byte{})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	if err := keys.Seal(&cert, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: raw})); err != nil {
		t.Fatal(err)
	}
	cfg := testSnapshot()
	cfg.Certificates = []domain.Certificate{cert}
	policy := domain.NewTLSPolicy()
	policy.ID, policy.Name, policy.ServerName = "tls", "tls", "example.org"
	policy.CertificateIDs = []string{cert.ID}
	cfg.TLSPolicies = []domain.TLSPolicy{policy}
	cfg.Listeners[0].TLSMode, cfg.Listeners[0].TLSPolicyID = domain.TLSTermination, &policy.ID
	cfg.Pools[0].TLSEnabled, cfg.Pools[0].TLSPolicyID = true, &policy.ID
	if _, err := New().compile(t.Context(), cfg); err == nil {
		t.Fatal("accepted a missing keystore")
	}
	r := NewWithKeys(keys)
	out, err := r.compile(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	server, client := out.Listeners[0].TLS, out.Pools[0].TLS
	if len(server.Certificates) != 1 || server.Certificates[0].PrivateKey == nil || len(client.Certificates) != 0 || client.ServerName != policy.ServerName {
		t.Fatal("incorrect TLS roles")
	}
	cert.SealedKey[0] ^= 1
	if _, err := r.compile(t.Context(), cfg); err == nil {
		t.Fatal("accepted damaged key")
	}
}
