package balancer

import (
	"math"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
)

// Give idle, unmeasured servers a first request. While a sample is pending,
// prefer measured alternatives. If all samples are pending, compare load.
func (t *tier) responseTime(c Candidate) time.Duration {
	elapsed := t.latency[c.Server.ID]
	if elapsed == 0 && c.Active > 0 {
		return math.MaxInt64
	}
	return elapsed
}

// Observe gives a new response 1/8 of the smoothed latency.
func (s *Selector) Observe(server *plan.Server, elapsed time.Duration) {
	samples := s.group(server.IsBackup).latency
	if elapsed <= 0 || samples == nil {
		return
	}
	prev := samples[server.ID]
	if prev == 0 {
		samples[server.ID] = elapsed
		return
	}
	samples[server.ID] = prev + (elapsed-prev)/8
}
