package engine_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine"
	"github.com/guhansattanathan/LifelineLB/internal/engine/balancer"
	"github.com/guhansattanathan/LifelineLB/internal/engine/connection"
)

func configureBackend(t *testing.T, r *engine.Runtime, ln net.Listener, protocol domain.Protocol) {
	t.Helper()
	addr := ln.Addr().(*net.TCPAddr)
	pool := domain.NewBackendPool()
	pool.ID, pool.Protocol, pool.MaxConnections = "pool", protocol, 1
	s := domain.NewBackendServer(pool.ID)
	s.ID, s.Port, s.Address = "one", uint16(addr.Port), addr.IP.String()
	pool.Servers = []domain.BackendServer{s}
	p, err := r.Prepare(t.Context(), &config.Snapshot{Settings: domain.NewGlobalSettings(), Pools: []domain.BackendPool{pool}})
	if err != nil {
		t.Fatal(err)
	}
	p.Activate()
}

func TestBackendStreamAcrossReload(t *testing.T) {
	ln := listenTest(t, "127.0.0.1:0")
	r := testRuntime(t)
	configureBackend(t, r, ln, domain.ProtocolTCP)
	ip := netip.Addr{}
	c, err := r.DialBackend(t.Context(), "pool", ip)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	peer, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	peer.SetDeadline(time.Now().Add(5 * time.Second))
	c.SetDeadline(time.Now().Add(5 * time.Second))
	configureBackend(t, r, ln, domain.ProtocolTCP)
	if _, err := r.DialBackend(t.Context(), "pool", ip); !errors.Is(err, balancer.ErrNoBackend) {
		t.Fatal(err)
	}
	if _, err := c.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := c.(interface{ CloseWrite() error }).CloseWrite(); err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(peer)
	if err != nil || string(data) != "hello" {
		t.Fatal(string(data), err)
	}
	if _, err := peer.Write([]byte("ok")); err != nil {
		t.Fatal(err)
	}
	var reply [2]byte
	if _, err := io.ReadFull(c, reply[:]); err != nil || string(reply[:]) != "ok" {
		t.Fatal(err)
	}
	c.Close()
	c.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	next, err := r.DialBackend(ctx, "pool", ip)
	if err != nil {
		t.Fatal(err)
	}
	next.SetDeadline(time.Now().Add(3 * time.Second))
	cancel()
	if _, err := next.Read(reply[:]); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("stream survived cancellation: %v", err)
	}
}

func TestHTTPDrain(t *testing.T) {
	unblock := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		select {
		case <-unblock:
			io.WriteString(w, "finished")
		case <-req.Context().Done():
		}
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	r := testRuntime(t)
	configureBackend(t, r, srv.Listener, domain.ProtocolHTTP)
	ip := netip.Addr{}
	if _, err := r.DialBackend(ctx, "pool", ip); !errors.Is(err, connection.ErrProtocol) {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(ctx, "GET", "http://service.example/", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := r.RoundTripBackend("pool", ip, req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	configureBackend(t, r, srv.Listener, domain.ProtocolHTTP)
	stopped, stop := context.WithCancel(ctx)
	stop()
	if err := r.Shutdown(stopped); !errors.Is(err, context.Canceled) {
		t.Fatal("did not wait for body", err)
	}
	close(unblock)
	data, err := io.ReadAll(resp.Body)
	if err != nil || string(data) != "finished" {
		t.Fatal(string(data), err)
	}
	if err := r.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
}
