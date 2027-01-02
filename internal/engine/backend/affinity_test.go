package backend

import (
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func TestSourceAffinity(t *testing.T) {
	cfg := fixture()
	p := &cfg.Pools[0]
	p.Algorithm = domain.AlgorithmRoundRobin
	policy := domain.NewAffinityPolicy()
	p.Affinity = &policy
	m := New()
	g := prepare(t, m, cfg)
	g.Activate()
	pool := g.Pool("pool")
	ip := netip.MustParseAddr("2001:db8::1")
	pick := func(id string) *Lease {
		t.Helper()
		l, err := pool.Select(ip)
		if err != nil {
			t.Fatal(err)
		}
		if l.Server().ID != id {
			t.Fatal("expected", id, "got", l.Server().ID)
		}
		return l
	}
	a := pick("a")
	pick("b").Release()
	a.Release()
	pick("a").Release()
	pool.SetDraining("a", true)
	pick("b").Release()
	pool.SetDraining("a", false)
	pick("a").Release()
	pool.SetHealth("a", Unhealthy)
	pick("b").Release()
	pool.SetHealth("a", Healthy)
	pick("a").Release()
}

func TestConcurrentStickySelection(t *testing.T) {
	cfg := fixture()
	p := &cfg.Pools[0]
	p.Algorithm = domain.AlgorithmRoundRobin
	p.MaxConnections = 0
	p.Servers[0].MaxConnections = 0
	p.Servers[1].IsBackup = false
	p.Primary = append(p.Primary, p.Backup...)
	p.Backup = nil
	policy := domain.NewAffinityPolicy()
	p.Affinity = &policy
	m := New()
	g := prepare(t, m, cfg)
	g.Activate()
	ip := netip.MustParseAddr("192.0.2.7")
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			l, err := g.Pool("pool").Select(ip)
			if err != nil {
				t.Error(err)
				return
			}
			defer l.Release()
			if l.Server().ID != "a" {
				t.Error(l.Server().ID)
			}
		})
	}
	wg.Wait()
	next := prepare(t, m, cfg)
	next.Activate()
	l, err := next.Pool("pool").Select(ip)
	if err != nil || l.Server().ID != "a" {
		t.Fatal("reload lost session", err)
	}
	l.Release()
	updated := *p
	newPolicy := policy
	newPolicy.TTL = time.Minute
	updated.Affinity = &newPolicy
	newCfg := *cfg
	newCfg.Pools = append(newCfg.Pools[:0:0], updated)
	changed := prepare(t, m, &newCfg)
	changed.Activate()
	l, err = changed.Pool("pool").Select(ip)
	if err != nil || l.Server().ID != "b" {
		t.Fatal("changed policy retained session", err)
	}
	l.Release()
}
