package engine

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine/backend"
)

func stage(t *testing.T, r *Runtime, name string) config.PreparedConfig {
	t.Helper()
	cfg := &config.Snapshot{Settings: domain.NewGlobalSettings()}
	cfg.Settings.InstanceName = name
	p, err := r.Prepare(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPublication(t *testing.T) {
	r := testRuntime(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cfg := loopbackSnapshot(t)
	p, err := r.Prepare(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	cfg.Pools[0].Servers[0].Name = "changed"
	if _, err := r.Report(t.Context()); !errors.Is(err, ErrNotActive) {
		t.Fatal(err)
	}
	p.Activate()
	stage(t, r, "discarded").Discard()
	if p, err := r.Prepare(ctx, cfg); p != nil || !errors.Is(err, context.Canceled) {
		t.Fatal(p, err)
	}
	for range 2 {
		report, err := r.Report(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		s := report.Status
		if !s.ServingTraffic || s.State != "running" || s.EnabledListeners != 1 || s.BackendServers != 2 || s.Source != "engine" {
			t.Fatal(s)
		}
		pool := report.Pools[0]
		if pool.EnabledServers != 1 || pool.Health != "unknown" || pool.Servers[0].Name != "original" || pool.Servers[1].Health != "disabled" {
			t.Fatal(pool)
		}
		pool.Servers[0].Name = "edited"
	}
}

func TestReloadAndShutdown(t *testing.T) {
	r := testRuntime(t)
	stage(t, r, "first").Activate()
	first, err := r.acquire()
	if err != nil {
		t.Fatal(err)
	}
	stage(t, r, "second").Activate()
	report, err := r.Report(t.Context())
	if err != nil || report.Status.InstanceName != "second" || first.Settings.InstanceName != "first" {
		t.Fatal(report, err)
	}
	pending := stage(t, r, "third")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := r.Shutdown(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := r.Prepare(t.Context(), &config.Snapshot{Settings: first.Settings}); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if _, err := r.Report(t.Context()); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	pending.Activate()
	if err := r.Shutdown(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	done := make(chan error, 2)
	wait, stop := context.WithTimeout(t.Context(), 3*time.Second)
	defer stop()
	for range 2 {
		go func() { done <- r.Shutdown(wait) }()
	}
	r.release()
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if r.active != nil {
		t.Fatal("retained snapshot after shutdown")
	}
}

func TestConcurrentReload(t *testing.T) {
	base := loopbackSnapshot(t)
	r := testRuntime(t)
	publish := func(name string) {
		cfg := base.Clone()
		cfg.Settings.InstanceName = name
		cfg.Pools[0].Name = name
		p, err := r.Prepare(t.Context(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		p.Activate()
	}
	publish("a")
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 500 {
			report, err := r.Report(t.Context())
			if err != nil || len(report.Pools) != 1 || report.Pools[0].Name != report.Status.InstanceName {
				t.Errorf("inconsistent report: %+v, %v", report, err)
				return
			}
		}
	}()
	for range 250 {
		publish("b")
		publish("a")
	}
	<-done
}

func testSnapshot() *config.Snapshot {
	pool := domain.NewBackendPool()
	pool.ID = "pool"
	pool.Protocol = domain.ProtocolHTTP
	pool.Servers = []domain.BackendServer{{ID: "one", PoolID: pool.ID, Name: "original", Address: "::1", Port: 8080, Weight: 1, IsEnabled: true}, {ID: "two", PoolID: pool.ID}}
	l := domain.NewListener()
	l.ID = "listener"
	l.Port = 80
	l.BindAddress = domain.BindDualStack
	l.Protocol = pool.Protocol
	l.DefaultPoolID = pool.ID
	return &config.Snapshot{Settings: domain.NewGlobalSettings(), Pools: []domain.BackendPool{pool}, Listeners: []domain.Listener{l}}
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

func testRuntime(t *testing.T) *Runtime {
	t.Helper()
	r := New()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := r.Shutdown(ctx); err != nil {
			t.Error(err)
		}
	})
	return r
}

func listenTest(t *testing.T, address string) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp4", address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	return ln
}

func loopbackSnapshot(t *testing.T) *config.Snapshot {
	t.Helper()
	ln := listenTest(t, "127.0.0.1:0")
	defer ln.Close()
	cfg := testSnapshot()
	cfg.Listeners[0].BindAddress = "127.0.0.1"
	cfg.Listeners[0].Port = uint16(ln.Addr().(*net.TCPAddr).Port)
	return cfg
}

func TestRuntimeBackendLifecycle(t *testing.T) {
	r := testRuntime(t)
	cfg := testSnapshot()
	cfg.Listeners = nil
	cfg.Pools[0].MaxConnections = 1
	publish := func(commit bool) {
		p, err := r.Prepare(t.Context(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		if commit {
			p.Activate()
		} else {
			p.Discard()
		}
	}
	publish(true)
	pool := r.active.backends.Pool("pool")
	if !pool.SetHealth("one", backend.Healthy) {
		t.Fatal("health update rejected")
	}
	lease, ok := pool.Reserve("one")
	if !ok {
		t.Fatal("reservation rejected")
	}
	defer lease.Release()
	cfg.Pools[0].Name = "renamed"
	publish(false)
	if pool != r.active.backends.Pool("pool") {
		t.Fatal("discard replaced live pool")
	}
	publish(true)
	report, err := r.Report(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	got := report.Pools[0]
	if got.Name != "renamed" || got.Health != "healthy" || got.ActiveConnections != 1 || got.Servers[0].ActiveConnections != 1 || report.Traffic.ActiveConnections != 0 {
		t.Fatal(report)
	}
	if len(r.active.backends.Pool("pool").Candidates()) != 0 {
		t.Fatal("reload lost reservation")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := r.Shutdown(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	lease.Release()
}
