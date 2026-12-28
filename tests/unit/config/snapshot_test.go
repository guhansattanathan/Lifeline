package config_test

import (
	"reflect"
	"testing"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func TestCloneIsolation(t *testing.T) {
	fixture := func() *config.Snapshot {
		id, port := "policy", uint16(443)
		return &config.Snapshot{
			Settings:            domain.GlobalSettings{DefaultTLSPolicyID: &id},
			Certificates:        []domain.Certificate{{Domains: []string{"example.org"}}},
			TLSPolicies:         []domain.TLSPolicy{{CertificateIDs: []string{"cert"}, TrustedCAIDs: []string{"ca"}, CipherSuites: []uint16{1}}},
			HealthCheckPolicies: []domain.HealthCheckPolicy{{Port: &port, TLSPolicyID: &id, ExpectedStatusCodes: []uint16{200}}},
			RateLimitPolicies:   []domain.RateLimitPolicy{{ID: "limit"}},
			AffinityPolicies:    []domain.AffinityPolicy{{ID: "affinity"}},
			Pools:               []domain.BackendPool{{AffinityPolicyID: &id, Servers: []domain.BackendServer{{RateLimitPolicyID: &id}}}},
			RoutingPolicies:     []domain.RoutingPolicy{{Rules: []domain.RoutingRule{{Headers: map[string]string{"X-Test": "original"}}}}},
			Listeners:           []domain.Listener{{RoutingPolicyID: &id}},
		}
	}
	original := fixture()
	c := original.Clone()
	if !reflect.DeepEqual(c, original) {
		t.Fatal("clone changed snapshot values")
	}
	*c.Settings.DefaultTLSPolicyID = "new"
	c.Certificates[0].Domains[0] = "other.org"
	c.TLSPolicies[0].CertificateIDs[0] = "other"
	c.TLSPolicies[0].TrustedCAIDs[0] = "other"
	c.TLSPolicies[0].CipherSuites[0]++
	*c.HealthCheckPolicies[0].Port = 80
	*c.HealthCheckPolicies[0].TLSPolicyID = "other"
	c.HealthCheckPolicies[0].ExpectedStatusCodes[0]++
	c.RateLimitPolicies[0].ID = "other"
	c.AffinityPolicies[0].ID = "other"
	*c.Pools[0].AffinityPolicyID = "other"
	*c.Pools[0].Servers[0].RateLimitPolicyID = "other"
	c.Pools[0].Servers[0].RateLimitPolicyID = nil
	c.RoutingPolicies[0].Rules[0].Headers["X-Test"] = "changed"
	c.RoutingPolicies[0].Rules[0].Headers = nil
	*c.Listeners[0].RoutingPolicyID = "other"
	if !reflect.DeepEqual(original, fixture()) {
		t.Fatal("editing clone changed original")
	}
}

func TestCloneEmpty(t *testing.T) {
	if (*config.Snapshot)(nil).Clone() != nil {
		t.Fatal("expected nil clone")
	}
	s := &config.Snapshot{Listeners: []domain.Listener{}, Pools: []domain.BackendPool{{}}}
	if !reflect.DeepEqual(s, s.Clone()) {
		t.Fatal("clone must preserve nil and empty fields")
	}
}
