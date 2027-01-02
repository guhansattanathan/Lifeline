package health

import (
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func TestThresholds(t *testing.T) {
	c := domain.NewHealthCheckPolicy(domain.ProtocolHTTP)
	var s State
	for i, step := range []struct {
		ok   bool
		want Status
	}{
		{true, Unknown}, {false, Unknown}, {true, Unknown}, {true, Healthy},
		{false, Healthy}, {false, Healthy}, {true, Healthy},
		{false, Healthy}, {false, Healthy}, {false, Unhealthy},
		{true, Unhealthy}, {true, Healthy},
	} {
		s.Probe(&c, step.ok)
		if s.Status != step.want {
			t.Fatalf("step %d: got %v want %v", i, s.Status, step.want)
		}
	}
	now := time.Now()
	for range 3 {
		s.Traffic(&c, false, now)
	}
	if s.Status != Unhealthy {
		t.Fatal(s)
	}
	for range 3 {
		s.Traffic(&c, true, now)
	}
	s.Probe(&c, true)
	if s.Status != Unhealthy {
		t.Fatal("passive success bypassed active recovery threshold")
	}
	s.Probe(&c, true)
	s.Traffic(&c, false, now)
	if s.Status != Healthy {
		t.Fatal("failure streak survived recovery")
	}
}

func TestPassiveTrial(t *testing.T) {
	c := domain.NewHealthCheckPolicy(domain.ProtocolTCP)
	c.ActiveEnabled = false
	c.UnhealthyThreshold = 2
	var s State
	now := time.Now()
	s.Traffic(&c, false, now)
	s.Traffic(&c, false, now)
	if s.RetryAllowed(0, now) || s.Status != Unhealthy {
		t.Fatal(s)
	}
	now = now.Add(c.Interval)
	if !s.RetryAllowed(0, now) || s.RetryAllowed(1, now) {
		t.Fatal("trial must be exclusive")
	}
	s.Traffic(&c, true, now)
	s.Traffic(&c, false, now)
	if s.RetryAllowed(0, now) {
		t.Fatal("failed trial did not restart cooldown")
	}
	now = now.Add(c.Interval)
	s.Traffic(&c, true, now)
	s.Traffic(&c, true, now)
	if s.Status != Healthy || s.RetryAllowed(0, now) {
		t.Fatal(s)
	}
}
