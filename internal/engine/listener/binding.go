package listener

import (
	"net"
	"strconv"

	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
)

type binding struct {
	network, address string
}

func bindings(l *plan.Listener) []binding {
	if l.Network == "tcp" {
		// Go's generic wildcard can silently fall back to one address family.
		// Require both families for an explicit dual-stack listener.
		return []binding{{"tcp4", endpoint("0.0.0.0", l.Port)}, {"tcp6", endpoint("::", l.Port)}}
	}
	return []binding{{l.Network, l.Endpoint}}
}

func endpoint(host string, port uint16) string {
	return net.JoinHostPort(host, strconv.Itoa(int(port)))
}
