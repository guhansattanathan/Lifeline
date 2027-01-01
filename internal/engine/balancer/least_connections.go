package balancer

// Rotate ties, including when only a subset of the tier is equally loaded.
func (t *tier) least(c []Candidate, byLatency bool) int {
	start := t.next(c)
	best := start
	for n := 1; n < len(c); n++ {
		i := (start + n) % len(c)
		if byLatency {
			a, b := t.responseTime(c[i]), t.responseTime(c[best])
			if a != b {
				if a < b {
					best = i
				}
				continue
			}
		}
		if c[i].Active < c[best].Active {
			best = i
		}
	}
	return best
}
