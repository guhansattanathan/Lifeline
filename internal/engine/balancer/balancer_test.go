package balancer

import (
	"errors"
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
)

func candidates() []Candidate {
	var c []Candidate
	for _, id := range []string{"a", "b", "c"} {
		c = append(c, Candidate{Server: &plan.Server{BackendServer: domain.BackendServer{ID: id, Weight: 1}}})
	}
	return c
}

func picks(t *testing.T, s *Selector, c []Candidate, n int) string {
	t.Helper()
	var ids string
	for range n {
		v, err := s.Select(c, netip.Addr{})
		if err != nil {
			t.Fatal(err)
		}
		ids += v.ID
	}
	return ids
}

func TestRoundRobin(t *testing.T) {
	c := candidates()
	s := New(domain.AlgorithmRoundRobin)
	if got := picks(t, s, c, 5); got != "abcab" {
		t.Fatal(got)
	}
	backup := candidates()
	for _, v := range backup {
		v.Server.IsBackup = true
	}
	if got := picks(t, s, backup, 1) + picks(t, s, c, 1); got != "ac" {
		t.Fatal(got)
	}
	if _, err := s.Select(nil, netip.Addr{}); !errors.Is(err, ErrNoBackend) {
		t.Fatal(err)
	}
}

func TestSmoothWeights(t *testing.T) {
	c := candidates()
	c[0].Server.Weight = 5
	s := New(domain.AlgorithmWeightedRoundRobin)
	if got := picks(t, s, c, 14); got != "aabacaaaabacaa" {
		t.Fatal(got)
	}
	c[0].Server.Weight = 65535
	c[1].Server.Weight = 65535
	if got := picks(t, New(domain.AlgorithmWeightedRoundRobin), c[:2], 6); got != "ababab" {
		t.Fatal(got)
	}
}

func TestIPHash(t *testing.T) {
	c := candidates()
	s := New(domain.AlgorithmIPHash)
	if _, err := s.Select(c, netip.Addr{}); !errors.Is(err, ErrClientIP) {
		t.Fatal(err)
	}
	pick := func(c []Candidate, ip netip.Addr) string {
		v, err := s.Select(c, ip)
		if err != nil {
			t.Fatal(err)
		}
		return v.ID
	}
	reversed := slices.Clone(c)
	slices.Reverse(reversed)
	seen := map[string]bool{}
	for i := range 200 {
		ip := netip.AddrFrom4([4]byte{192, 0, 2, byte(i)})
		id := pick(c, ip)
		seen[id] = true
		if pick(reversed, netip.AddrFrom16(ip.As16())) != id {
			t.Fatal("unstable hash", ip)
		}
		if id != "c" && pick(c[:2], ip) != id {
			t.Fatal("unnecessary remap", ip)
		}
	}
	if len(seen) != 3 {
		t.Fatal(seen)
	}
	ip := netip.MustParseAddr("2001:db8::1")
	if pick(c, ip) != pick(reversed, ip) {
		t.Fatal(ip)
	}
}

func TestLeastConnections(t *testing.T) {
	c := candidates()
	c[1].Active = 4
	if got := picks(t, New(domain.AlgorithmLeastConnections), c, 6); got != "acacac" {
		t.Fatal(got)
	}
}

func TestResponseTime(t *testing.T) {
	c := candidates()[:2]
	s := New(domain.AlgorithmLeastResponseTime)
	if got := picks(t, s, c, 4); got != "abab" {
		t.Fatal(got)
	}
	s.Observe(c[0].Server, 8*time.Millisecond)
	if got := picks(t, s, c, 1); got != "b" {
		t.Fatal(got)
	}
	c[1].Active = 1
	if got := picks(t, s, c, 2); got != "aa" {
		t.Fatal("pending first sample", got)
	}
	c[1].Active = 0
	s.Observe(c[1].Server, 12*time.Millisecond)
	s.Observe(c[0].Server, 24*time.Millisecond)
	if got := picks(t, s, c, 1); got != "a" {
		t.Fatal(got)
	}
	s.Observe(c[0].Server, 50*time.Millisecond)
	if got := picks(t, s, c, 1); got != "b" {
		t.Fatal(got)
	}
}
