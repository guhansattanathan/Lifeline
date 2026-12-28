package domain_test

import (
	"testing"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func TestNewBackendServer(t *testing.T) {
	s := domain.NewBackendServer("web")
	if s.PoolID != "web" || s.Weight != 1 || !s.IsEnabled || s.IsBackup || s.MaxConnections != 0 {
		t.Fatalf("unexpected defaults: %+v", s)
	}
}

func TestSharedEndpointMemberships(t *testing.T) {
	a := domain.NewBackendServer("public")
	b := domain.NewBackendServer("internal")
	a.ID, b.ID = "a", "b"
	a.Address, a.Port = "api.local", 8080
	b.Address, b.Port = a.Address, a.Port
	a.Weight, a.MaxConnections = 5, 100
	b.IsEnabled, b.IsBackup = false, true
	if a.PoolID != "public" || b.PoolID != "internal" || !a.IsEnabled || a.IsBackup ||
		b.Weight != 1 || b.MaxConnections != 0 {
		t.Fatalf("unexpected memberships: %+v, %+v", a, b)
	}
}
