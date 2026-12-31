package backend

import (
	"sync"
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
)

func fixture() *plan.Configuration {
	p := plan.Pool{BackendPool: domain.BackendPool{ID: "pool", IsEnabled: true, Protocol: domain.ProtocolTCP, MaxConnections: 2}}
	p.Servers = []plan.Server{
		{BackendServer: domain.BackendServer{ID: "a", IsEnabled: true, MaxConnections: 1}, Endpoint: "a:80"},
		{BackendServer: domain.BackendServer{ID: "b", IsEnabled: true, IsBackup: true}, Endpoint: "b:80"},
		{BackendServer: domain.BackendServer{ID: "off"}},
	}
	p.Primary = []*plan.Server{&p.Servers[0]}
	p.Backup = []*plan.Server{&p.Servers[1]}
	return &plan.Configuration{Pools: []plan.Pool{p}}
}

func prepare(t *testing.T, m *Manager, cfg *plan.Configuration) *Generation {
	t.Helper()
	g, err := m.Prepare(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func want(t *testing.T, p *Pool, id string) {
	t.Helper()
	c := p.Candidates()
	if id == "" && len(c) == 0 {
		return
	}
	if len(c) != 1 || c[0].Server.ID != id {
		t.Fatalf("expected %q, got %+v", id, c)
	}
}

func TestEligibility(t *testing.T) {
	m := New()
	cfg := fixture()
	check := domain.NewHealthCheckPolicy(domain.ProtocolTCP)
	cfg.Pools[0].Check = &check
	g := prepare(t, m, cfg)
	p := g.Pool("pool")
	g.Activate()
	want(t, p, "")
	if p.SetHealth("off", Healthy) || p.SetHealth("missing", Healthy) {
		t.Fatal("invalid observation accepted")
	}
	p.SetHealth("b", Healthy)
	p.SetHealth("a", Unhealthy)
	want(t, p, "b")
	report, err := g.Report(t.Context())
	if err != nil || !report[0].UsingBackup || report[0].Health != "degraded" || report[0].HealthyServers != 1 {
		t.Fatal(report, err)
	}
	p.SetHealth("a", Healthy)
	want(t, p, "a")
	if _, ok := p.Reserve("b"); ok {
		t.Fatal("stale backup selected after recovery")
	}
	p.SetDraining("a", true)
	want(t, p, "b")
	p.SetDraining("a", false)
	a, ok := p.Reserve("a")
	if !ok {
		t.Fatal("primary unavailable")
	}
	want(t, p, "b")
	b, ok := p.Reserve("b")
	if !ok {
		t.Fatal("backup unavailable")
	}
	want(t, p, "")
	if _, ok := p.Reserve("b"); ok {
		t.Fatal("pool limit exceeded")
	}
	a.Release()
	a.Release()
	want(t, p, "a")
	b.Release()
	report, err = g.Report(t.Context())
	if err != nil || report[0].UsingBackup || report[0].Health != "healthy" {
		t.Fatal(report, err)
	}
}

func TestReloadAndDrain(t *testing.T) {
	m := New()
	first := prepare(t, m, fixture())
	first.Activate()
	old := first.Pool("pool")
	want(t, old, "a")
	lease, ok := old.Reserve("a")
	if !ok {
		t.Fatal("expected reservation")
	}
	next := prepare(t, m, fixture())
	want(t, next.Pool("pool"), "")
	old.SetHealth("a", Healthy)
	old.SetDraining("b", true)
	next.Activate()
	p := next.Pool("pool")
	want(t, old, "")
	if old.SetHealth("a", Unhealthy) {
		t.Fatal("stale probe accepted")
	}
	want(t, p, "")
	report, err := next.Report(t.Context())
	if err != nil || report[0].Servers[0].Health != "healthy" || report[0].Servers[1].Health != "draining" {
		t.Fatal(report, err)
	}
	replacement := fixture()
	replacement.Pools[0].Servers[0].Endpoint = "new:80"
	changed := prepare(t, m, replacement)
	changed.Activate()
	report, err = changed.Report(t.Context())
	if err != nil || report[0].Servers[0].Health != "unknown" {
		t.Fatal(report, err)
	}
	newer, ok := changed.Pool("pool").Reserve("a")
	if !ok || newer.Server().Endpoint != "new:80" || lease.Server().Endpoint != "a:80" {
		t.Fatal("replacement did not isolate server state")
	}
	done := m.Stop()
	want(t, changed.Pool("pool"), "")
	newer.Release()
	select {
	case <-done:
		t.Fatal("retired lease still active")
	default:
	}
	lease.Release()
	select {
	case <-m.Stop():
	case <-time.After(time.Second):
		t.Fatal("drain timed out")
	}
}

func TestConcurrentCapacity(t *testing.T) {
	for _, limit := range []string{"pool", "member"} {
		t.Run(limit, func(t *testing.T) {
			cfg := fixture()
			p := &cfg.Pools[0]
			p.MaxConnections = 0
			p.Servers[0].MaxConnections = 0
			if limit == "pool" {
				p.MaxConnections = 5
			} else {
				p.Servers[0].MaxConnections = 5
			}
			g := prepare(t, New(), cfg)
			g.Activate()
			pool := g.Pool("pool")
			leases := make(chan *Lease, 64)
			var wg sync.WaitGroup
			for range cap(leases) {
				wg.Go(func() {
					if l, ok := pool.Reserve("a"); ok {
						leases <- l
					}
				})
			}
			wg.Wait()
			close(leases)
			if len(leases) != 5 {
				t.Fatal(len(leases))
			}
			for l := range leases {
				wg.Go(l.Release)
				wg.Go(l.Release)
			}
			wg.Wait()
			want(t, pool, "a")
			if pool.Candidates()[0].Active != 0 {
				t.Fatal("leaked capacity")
			}
		})
	}
}
