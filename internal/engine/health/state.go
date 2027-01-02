package health

import (
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

type Status uint8

const (
	Unknown Status = iota
	Healthy
	Unhealthy
)

// State lives on one backend membership under the backend manager's lock.
type State struct {
	Status          Status
	active, passive streak
	retryAt         time.Time
}

type streak struct{ successes, failures uint16 }

func (s *streak) observe(check *domain.HealthCheckPolicy, ok bool) Status {
	if ok {
		s.failures = 0
		if s.successes < check.HealthyThreshold {
			s.successes++
		}
		if s.successes >= check.HealthyThreshold {
			return Healthy
		}
	} else {
		s.successes = 0
		if s.failures < check.UnhealthyThreshold {
			s.failures++
		}
		if s.failures >= check.UnhealthyThreshold {
			return Unhealthy
		}
	}
	return Unknown
}

func (s *State) Probe(check *domain.HealthCheckPolicy, ok bool) {
	if check == nil || !check.ActiveEnabled {
		return
	}
	if result := s.active.observe(check, ok); result != Unknown {
		if s.Status == Unhealthy && result == Healthy {
			s.passive = streak{}
		}
		s.Status = result
	}
}

// Passive failures can eject a server, but only active probes can restore
// one when active checks are configured. Do not combine the two streaks.
func (s *State) Traffic(check *domain.HealthCheckPolicy, ok bool, now time.Time) {
	if check == nil || !check.PassiveEnabled {
		return
	}
	if check.ActiveEnabled && s.Status == Unhealthy {
		return
	}
	result := s.passive.observe(check, ok)
	if result == Unhealthy || (!ok && s.Status == Unhealthy) {
		s.Status = Unhealthy
		s.active = streak{}
		if !check.ActiveEnabled {
			delay := check.Interval
			if delay <= 0 {
				delay = 5 * time.Second
			}
			s.retryAt = now.Add(delay)
		}
	} else if !check.ActiveEnabled && result == Healthy {
		s.Status = Healthy
		s.retryAt = time.Time{}
	}
}

// A passive-only member needs real traffic to recover. Admit one trial at a
// time after cooldown, retaining the unhealthy status until the success threshold.
func (s *State) RetryAllowed(active uint64, now time.Time) bool {
	return active == 0 && !s.retryAt.IsZero() && !now.Before(s.retryAt)
}
