package engine

import (
	"errors"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine/backend"
	"github.com/guhansattanathan/LifelineLB/internal/engine/balancer"
)

func TestRuntimeSelection(t *testing.T) {
	r := testRuntime(t)
	cfg := testSnapshot()
	cfg.Listeners = nil
	p := &cfg.Pools[0]
	s := p.Servers[0]
	s.ID = "second"
	s.Port++
	p.Servers = append(p.Servers, s)
	s.ID, s.Port, s.IsBackup = "spare", 9999, true
	p.Servers = append(p.Servers, s)
	publish := func() {
		next, err := r.Prepare(t.Context(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		next.Activate()
	}
	selectID := func(id string) *backend.Lease {
		t.Helper()
		l, err := r.SelectBackend(p.ID, netip.Addr{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(l.Release)
		if l.Server().ID != id {
			t.Fatalf("got %s, want %s", l.Server().ID, id)
		}
		return l
	}
	p.Algorithm = domain.AlgorithmRoundRobin
	publish()
	selectID("one").Release()
	old := r.active.backends.Pool(p.ID)
	p.Name = "renamed"
	publish()
	selectID("second").Release()
	if _, err := old.Select(netip.Addr{}); !errors.Is(err, balancer.ErrNoBackend) {
		t.Fatal(err)
	}
	live := r.active.backends.Pool(p.ID)
	live.SetHealth("one", backend.Unhealthy)
	live.SetDraining("second", true)
	selectID("spare").Release()
	live.SetHealth("one", backend.Healthy)
	selectID("one").Release()
	live.SetDraining("second", false)
	p.Algorithm = domain.AlgorithmLeastResponseTime
	publish()
	slow := selectID("one")
	slow.ObserveResponse(20 * time.Millisecond)
	slow.Release()
	fast := selectID("second")
	fast.ObserveResponse(time.Millisecond)
	fast.Release()
	publish()
	fast.ObserveResponse(time.Second)
	selectID("second").Release()
	p.Algorithm = domain.AlgorithmIPHash
	publish()
	if _, err := r.SelectBackend(p.ID, netip.Addr{}); !errors.Is(err, balancer.ErrClientIP) {
		t.Fatal(err)
	}
	report, err := r.Report(t.Context())
	if err != nil || report.Pools[0].ActiveConnections != 0 {
		t.Fatal(report, err)
	}
}

func TestConcurrentSelection(t *testing.T) {
	r := testRuntime(t)
	cfg := testSnapshot()
	cfg.Listeners = nil
	p := &cfg.Pools[0]
	p.Algorithm = domain.AlgorithmLeastConnections
	p.MaxConnections = 10
	s := p.Servers[0]
	s.ID, s.Port = "second", 8001
	p.Servers = append(p.Servers, s)
	next, err := r.Prepare(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	next.Activate()
	var wg sync.WaitGroup
	leases := make(chan *backend.Lease, 64)
	for range cap(leases) {
		wg.Go(func() {
			l, err := r.SelectBackend(p.ID, netip.Addr{})
			if err == nil {
				leases <- l
			} else if !errors.Is(err, balancer.ErrNoBackend) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	close(leases)
	counts := map[string]int{}
	for l := range leases {
		counts[l.Server().ID]++
		l.Release()
	}
	if counts["one"] != 5 || counts["second"] != 5 {
		t.Fatal(counts)
	}
}
