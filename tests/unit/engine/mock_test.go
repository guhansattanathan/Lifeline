package engine_test

import (
	"context"
	"errors"
	"testing"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine/mock"
)

func TestMockRuntimePublication(t *testing.T) {
	m := mock.New()
	cfg := config.Snapshot{Settings: domain.NewGlobalSettings()}
	p := domain.NewBackendPool()
	p.ID = "pool"
	b := domain.NewBackendServer(p.ID)
	b.ID = "original"
	p.Servers = append(p.Servers, b)
	cfg.Pools = append(cfg.Pools, p)
	pending, err := m.Prepare(t.Context(), &cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Report(t.Context()); err == nil {
		t.Fatal("premature publication")
	}
	pending.Activate()
	cfg.Pools[0].Servers[0].ID = "replacement"
	pending, err = m.Prepare(t.Context(), &cfg)
	if err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		r, err := m.Report(t.Context())
		if err != nil || r.Pools[0].Servers[0].ID != "original" || r.Traffic.TotalRequests != 0 {
			t.Fatal(r, err)
		}
		r.Pools[0].Servers[0].ID = "mutated"
	}
	check()
	pending.Discard()
	check()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := m.Prepare(ctx, &cfg); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := m.Report(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	check()
}
