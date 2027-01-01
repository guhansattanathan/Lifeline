package connection

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine/backend"
	"github.com/guhansattanathan/LifelineLB/internal/engine/balancer"
	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
)

func manager(t *testing.T, addr string, protocol domain.Protocol, config *tls.Config, timeout time.Duration) *Manager {
	t.Helper()
	p := plan.Pool{BackendPool: domain.NewBackendPool(), TLS: config}
	p.ID, p.Protocol, p.MaxConnections, p.TLSEnabled = "p", protocol, 1, config != nil
	p.ConnectTimeout, p.ResponseTimeout = timeout, timeout
	p.Servers = []plan.Server{{BackendServer: domain.BackendServer{ID: "s", IsEnabled: true, Weight: 1}, Endpoint: addr}}
	p.Primary = []*plan.Server{&p.Servers[0]}
	cfg := &plan.Configuration{Pools: []plan.Pool{p}}
	b := backend.New()
	g, err := b.Prepare(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	g.Activate()
	m := New(cfg, g)
	t.Cleanup(func() {
		m.Retire()
		select {
		case <-b.Stop():
		case <-time.After(3 * time.Second):
			t.Error("backend reservation leaked")
		}
	})
	return m
}

func reserve(t *testing.T, m *Manager) *Reservation {
	t.Helper()
	r, err := m.Reserve("p", m.pools["p"].spec.Protocol, netip.Addr{})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func request(t *testing.T) *http.Request {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "GET", "http://original.example/abc?q=1", nil)
	if err != nil {
		t.Fatal(err)
	}
	return req
}

func TestHTTPReuseAndLease(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "original.example" || r.RequestURI != "/abc?q=1" {
			t.Error(r.Host, r.RequestURI)
		}
		w.Header().Set("Peer", r.RemoteAddr)
		io.WriteString(w, "test")
	}))
	defer server.Close()
	m := manager(t, server.Listener.Addr().String(), domain.ProtocolHTTP, nil, 3*time.Second)
	var peer string
	for i := range 3 {
		req := request(t)
		resp, err := reserve(t, m).RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		if req.URL.Host != "original.example" {
			t.Fatal("mutated caller URL")
		}
		if i > 0 && resp.Header.Get("Peer") != peer {
			t.Fatal("idle socket was not reused")
		}
		peer = resp.Header.Get("Peer")
		if _, err := m.Reserve("p", domain.ProtocolHTTP, netip.Addr{}); !errors.Is(err, balancer.ErrNoBackend) {
			t.Fatal("body lost reservation", err)
		}
		if i < 2 {
			data, err := io.ReadAll(resp.Body)
			if err != nil || string(data) != "test" {
				t.Fatal(string(data), err)
			}
		}
		resp.Body.Close()
		resp.Body.Close()
	}
}

func TestVerifiedHTTPS(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	for _, name := range []string{"", "wrong.invalid"} {
		conf := &tls.Config{RootCAs: roots, ServerName: name, MinVersion: tls.VersionTLS12}
		m := manager(t, server.Listener.Addr().String(), domain.ProtocolHTTP, conf, 3*time.Second)
		resp, err := reserve(t, m).RoundTrip(request(t))
		if name == "" {
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.TLS == nil || len(resp.TLS.VerifiedChains) == 0 {
				t.Fatal("missing TLS verification")
			}
		} else {
			var mismatch x509.HostnameError
			if !errors.As(err, &mismatch) {
				t.Fatalf("expected verification failure, got %v", err)
			}
		}
	}
}

func TestHTTPHeaderTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer server.Close()
	m := manager(t, server.Listener.Addr().String(), domain.ProtocolHTTP, nil, 150*time.Millisecond)
	_, err := reserve(t, m).RoundTrip(request(t))
	var timeout net.Error
	if !errors.As(err, &timeout) || !timeout.Timeout() {
		t.Fatalf("expected timeout, got %v", err)
	}
}

func TestDialFailures(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	addr := ln.Addr().String()
	m := manager(t, addr, domain.ProtocolTCP, &tls.Config{MinVersion: tls.VersionTLS12}, 150*time.Millisecond)
	_, err = reserve(t, m).Dial(t.Context())
	var timeout net.Error
	if !errors.As(err, &timeout) || !timeout.Timeout() {
		t.Fatalf("expected TLS timeout, got %v", err)
	}
	ln.Close()
	plain := manager(t, addr, domain.ProtocolTCP, nil, 2*time.Second)
	if c, err := reserve(t, plain).Dial(t.Context()); err == nil {
		c.Close()
		t.Fatal("dial to closed port succeeded")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := reserve(t, plain).Dial(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
