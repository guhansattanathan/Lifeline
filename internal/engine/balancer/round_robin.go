package balancer

func (t *tier) next(c []Candidate) int {
	for i, v := range c {
		if v.Server.ID == t.last {
			return (i + 1) % len(c)
		}
	}
	return 0
}
