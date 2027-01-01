package proxy

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine/connection"
	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
)

// HTTP owns one HTTP server per enabled listener in this generation. The
// listener manager retains socket ownership and enforces connection limits.
type HTTP struct {
	servers  map[*plan.Listener]*httpEndpoint
	counters *Counters
}

func NewHTTP(cfg *plan.Configuration, connections *connection.Manager, counters *Counters) *HTTP {
	h := &HTTP{servers: make(map[*plan.Listener]*httpEndpoint), counters: counters}
	for i := range cfg.Listeners {
		l := &cfg.Listeners[i]
		if !l.IsEnabled || l.Protocol != domain.ProtocolHTTP {
			continue
		}
		timeout := l.IdleTimeout
		if timeout <= 0 {
			timeout = 10 * time.Second
		}
		s := &http.Server{
			Handler:           &httpHandler{listener: l, connections: connections, counters: counters},
			ReadHeaderTimeout: min(timeout, 10*time.Second),
			IdleTimeout:       l.IdleTimeout,
		}
		if l.TLSMode == domain.TLSTermination {
			s.TLSConfig = l.TLS.Clone()
			s.TLSConfig.NextProtos = []string{"h2", "http/1.1"}
		}
		h.servers[l] = &httpEndpoint{server: s, terminateTLS: l.TLSMode == domain.TLSTermination, incoming: make(chan net.Conn), closed: make(chan struct{})}
	}
	return h
}

func (h *HTTP) Serve(c net.Conn, l *plan.Listener) {
	e := h.servers[l]
	if e == nil {
		return
	}
	e.start.Do(func() {
		e.addr = c.LocalAddr()
		go func() { _ = e.server.Serve(e) }()
	})
	tracked := &httpConn{Conn: c, counters: h.counters, done: make(chan struct{})}
	select {
	case e.incoming <- tracked:
		// Keep the listener slot until net/http or an upgraded handler closes it.
		<-tracked.done
	case <-e.closed:
	}
}

// Retire drains existing requests and prevents stale keep-alive requests
// from using retired pools. The listener manager waits for connection close.
func (h *HTTP) Retire() {
	for _, e := range h.servers {
		e.Close()
		// Avoid starting a server for an unused or discarded listener.
		unused := false
		e.start.Do(func() { unused = true })
		if unused {
			continue
		}
		e.server.SetKeepAlivesEnabled(false)
		go e.server.Shutdown(context.Background())
	}
}

// httpEndpoint adapts already admitted sockets to net/http's Accept loop.
type httpEndpoint struct {
	server       *http.Server
	terminateTLS bool
	addr         net.Addr
	start, stop  sync.Once
	incoming     chan net.Conn
	closed       chan struct{}
}

func (e *httpEndpoint) Addr() net.Addr { return e.addr }
func (e *httpEndpoint) Accept() (net.Conn, error) {
	select {
	case c := <-e.incoming:
		// Serve has finished configuring ALPN before calling Accept.
		if e.terminateTLS {
			return tls.Server(c, e.server.TLSConfig), nil
		}
		return c, nil
	case <-e.closed:
		return nil, net.ErrClosed
	}
}
func (e *httpEndpoint) Close() error { e.stop.Do(func() { close(e.closed) }); return nil }

type httpConn struct {
	net.Conn
	counters *Counters
	done     chan struct{}
	once     sync.Once
}

func (c *httpConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	c.counters.Received.Add(uint64(n))
	return n, err
}
func (c *httpConn) Write(b []byte) (int, error) {
	n, err := c.Conn.Write(b)
	c.counters.Sent.Add(uint64(n))
	return n, err
}
func (c *httpConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(func() { close(c.done) })
	return err
}
