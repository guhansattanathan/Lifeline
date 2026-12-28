package sqlite

import (
	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func TestPersistence(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "lifeline.db")
	open := func() *Store {
		s, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return s
	}
	s := open()
	err := s.Update(ctx, func(c *config.Snapshot) error {
		if !reflect.DeepEqual(c.Settings, domain.NewGlobalSettings()) {
			t.Fatalf("unexpected settings: %+v", c.Settings)
		}
		p := c.Settings.NewBackendPool(false)
		p.ID, p.Name, p.Protocol = "web", "Web", domain.ProtocolHTTP
		b := c.Settings.NewBackendServer(p.ID)
		b.ID, b.Name, b.Address, b.Port = "server", "Server", "127.0.0.1", 8080
		p.Servers = []domain.BackendServer{b}
		c.Pools = []domain.BackendPool{p}
		r := domain.NewRoutingRule("routes")
		r.ID, r.Name, r.TargetPoolID = "one", "One", p.ID
		r.Headers["X-Version"] = "2"
		c.RoutingPolicies = []domain.RoutingPolicy{{ID: "routes", Name: "Routes", Rules: []domain.RoutingRule{r}}}
		l := c.Settings.NewListener(domain.TLSDisabled)
		l.ID, l.Name, l.Port, l.DefaultPoolID, l.Protocol, l.RoutingPolicyID = "http", "HTTP", 80, p.ID, domain.ProtocolHTTP, &r.PolicyID
		c.Listeners = []domain.Listener{l}
		c.Certificates = []domain.Certificate{{ID: "a", PrivateKeyRef: "secret/a"}, {ID: "b"}}
		tls := domain.NewTLSPolicy()
		tls.ID, tls.Name = "tls", "TLS"
		tls.CertificateIDs = []string{"b", "a"}
		tls.TrustedCAIDs = []string{"a"}
		c.TLSPolicies = []domain.TLSPolicy{tls}
		c.Settings.DefaultTLSPolicyID = &tls.ID
		c.Settings.DefaultConnectTimeout = 9 * time.Second
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = open()
	c, err := s.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if c.Settings.DefaultConnectTimeout != 9*time.Second || c.Pools[0].ConnectTimeout != 5*time.Second || c.Pools[0].Servers[0].Port != 8080 || c.RoutingPolicies[0].Rules[0].Headers["X-Version"] != "2" || c.Certificates[0].PrivateKeyRef != "secret/a" || !reflect.DeepEqual(c.TLSPolicies[0].CertificateIDs, []string{"b", "a"}) || c.TLSPolicies[0].TrustedCAIDs[0] != "a" {
		t.Fatalf("bad round trip: %+v", c)
	}
	err = s.Update(ctx, func(c *config.Snapshot) error { c.Listeners[0].DefaultPoolID = "missing"; return nil })
	if err == nil {
		t.Fatal("accepted dangling pool")
	}
	after, err := s.Load(ctx)
	if err != nil || !reflect.DeepEqual(c, after) {
		t.Fatalf("rollback failed: %v", err)
	}
}
