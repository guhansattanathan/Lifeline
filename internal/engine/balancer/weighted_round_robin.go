package balancer

// Smooth weighted round robin spreads high-weight selections over the cycle.
// Ineligible members accrue no credit.
func (t *tier) weighted(c []Candidate) int {
	best := 0
	var total int64
	for i, v := range c {
		id := v.Server.ID
		weight := int64(v.Server.Weight)
		total += weight
		t.scores[id] += weight
		if t.scores[id] > t.scores[c[best].Server.ID] {
			best = i
		}
	}
	t.scores[c[best].Server.ID] -= total
	return best
}
