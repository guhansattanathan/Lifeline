package balancer

import (
	"crypto/sha256"
	"encoding/binary"
	"net/netip"
)

// Rendezvous hashing keeps assignments stable across reordering and moves
// only clients whose winning server becomes unavailable on removal.
func ipHash(c []Candidate, ip netip.Addr) int {
	key := ip.As16()
	best := 0
	var high uint64
	for i, v := range c {
		h := sha256.New()
		h.Write(key[:])
		h.Write([]byte(v.Server.ID))
		var digest [sha256.Size]byte
		score := binary.BigEndian.Uint64(h.Sum(digest[:0]))
		if score > high || score == high && v.Server.ID < c[best].Server.ID {
			best, high = i, score
		}
	}
	return best
}
