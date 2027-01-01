// Package proxy forwards traffic between accepted clients and selected backends.
package proxy

import (
	"context"
	"crypto/tls"
	"net"
	"net/netip"
	"sync/atomic"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine/connection"
	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
)

// Counters span configuration generations. HTTP counts client wire bytes,
// while TCP counts relayed bytes, including any opaque TLS passthrough.
type Counters struct {
	Received, Sent, Errors, Requests atomic.Uint64
}

// TCP uses exactly one backend reservation for the lifetime of a stream.
type TCP struct {
	Connections *connection.Manager
	Counters    *Counters
}

// Serve borrows the accepted socket. The listener owns its final close.
func (p *TCP) Serve(client net.Conn, l *plan.Listener) {
	if l.Protocol != domain.ProtocolTCP {
		return
	}
	if err := p.forward(client, l); err != nil {
		p.Counters.Errors.Add(1)
	}
}

func (p *TCP) forward(client net.Conn, l *plan.Listener) error {
	var ip netip.Addr
	if addr, ok := client.RemoteAddr().(*net.TCPAddr); ok {
		ip = addr.AddrPort().Addr().Unmap()
	}
	if l.TLSMode == domain.TLSTermination {
		// Complete client authentication of the server before consuming pool capacity.
		secure := tls.Server(client, l.TLS)
		timeout := l.IdleTimeout
		if timeout <= 0 {
			timeout = 10 * time.Second
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		err := secure.HandshakeContext(ctx)
		cancel()
		if err != nil {
			return err
		}
		defer secure.Close()
		client = secure
	}
	reservation, err := p.Connections.Reserve(l.Default.ID, domain.ProtocolTCP, ip)
	if err != nil {
		return err
	}
	upstream, err := reservation.Dial(context.Background())
	if err != nil {
		return err
	}
	defer upstream.Close()
	return relay(client, upstream, l.IdleTimeout, p.Counters)
}
