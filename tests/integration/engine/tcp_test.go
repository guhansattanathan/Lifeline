package engine_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/control/keystore"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine"
)

func tcpFixture(t *testing.T, backends ...net.Listener) (*config.Snapshot, string) {
	t.Helper()
	cfg := loopbackSnapshot(t)
	l := cfg.Listeners[0]
	p := &cfg.Pools[0]
	for i, ln := range backends {
		s := domain.NewBackendServer(p.ID)
		s.ID, s.Name = strconv.Itoa(i), "backend"
		s.Address, s.Port = "127.0.0.1", uint16(ln.Addr().(*net.TCPAddr).Port)
		p.Servers = append(p.Servers, s)
	}
	return cfg, net.JoinHostPort(l.BindAddress, strconv.Itoa(int(l.Port)))
}

func acceptBackend(t *testing.T, ln net.Listener) net.Conn {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	ln.(*net.TCPListener).SetDeadline(deadline)
	c, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	c.SetDeadline(deadline)
	t.Cleanup(func() { c.Close() })
	return c
}

func transfer(t *testing.T, src, dst net.Conn, data []byte) {
	t.Helper()
	done := make(chan error, 1)
	go func() { _, err := src.Write(data); done <- err }()
	buf := make([]byte, len(data))
	if _, err := io.ReadFull(dst, buf); err != nil || !bytes.Equal(buf, data) {
		t.Fatalf("forwarding failed: %v", err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestTCPProxy(t *testing.T) {
	r := testRuntime(t)
	a, b := listenTest(t, "127.0.0.1:0"), listenTest(t, "127.0.0.1:0")
	cfg, addr := tcpFixture(t, a, b)
	prepareTest(t, r, cfg).Activate()
	first := connectTest(t, addr)
	peerA := acceptBackend(t, a)
	transfer(t, peerA, first, []byte("greeting"))
	second := connectTest(t, addr)
	peerB := acceptBackend(t, b)
	transfer(t, second, peerB, []byte("two"))
	payload := bytes.Repeat([]byte{0, 1, 255, 42}, 64000)
	transfer(t, first, peerA, payload)
	if err := first.(*net.TCPConn).CloseWrite(); err != nil {
		t.Fatal(err)
	}
	var buf [1]byte
	if _, err := peerA.Read(buf[:]); err != io.EOF {
		t.Fatal("missing client FIN", err)
	}
	transfer(t, peerA, first, []byte("reply"))
	peerA.Close()
	expectClosed(t, first)
	report, err := r.Report(t.Context())
	if err != nil || !report.Status.ServingTraffic || report.Traffic.BytesSent != 13 || report.Traffic.BytesReceived != uint64(len(payload)+3) || report.Traffic.TotalRequests != 0 {
		t.Fatal(report, err)
	}

	cfg.Pools[0].Servers = cfg.Pools[0].Servers[:1]
	prepareTest(t, r, cfg).Activate()
	third := connectTest(t, addr)
	peerC := acceptBackend(t, a)
	transfer(t, third, peerC, []byte("new"))
	transfer(t, peerB, second, []byte("still here"))
	if err := peerB.(*net.TCPConn).CloseWrite(); err != nil {
		t.Fatal(err)
	}
	expectClosed(t, second)
	transfer(t, second, peerB, []byte("reverse"))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := r.Shutdown(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal("active streams did not drain", err)
	}
	transfer(t, peerC, third, []byte("draining"))
	third.Close()
	peerC.Close()
	second.Close()
	peerB.Close()
	wait, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	if err := r.Shutdown(wait); err != nil {
		t.Fatal(err)
	}
}

func TestTCPIdleAndFailure(t *testing.T) {
	r := testRuntime(t)
	ln := listenTest(t, "127.0.0.1:0")
	cfg, addr := tcpFixture(t, ln)
	cfg.Listeners[0].IdleTimeout = 300 * time.Millisecond
	cfg.Pools[0].MaxConnections = 1
	prepareTest(t, r, cfg).Activate()
	client := connectTest(t, addr)
	peer := acceptBackend(t, ln)
	expectClosed(t, client)
	expectClosed(t, peer)
	ln.Close()
	expectClosed(t, connectTest(t, addr))
	report, err := r.Report(t.Context())
	if err != nil || report.Traffic.TotalErrors != 2 || report.Pools[0].ActiveConnections != 0 {
		t.Fatal(report, err)
	}
}

func testIdentity(t *testing.T) (*keystore.Keys, domain.Certificate, tls.Certificate, *x509.CertPool) {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), DNSNames: []string{"example.org"}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	cert := domain.Certificate{ID: "leaf", CertificatePEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))}
	keys, err := keystore.New([32]byte{})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	if err := keys.Seal(&cert, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: raw})); err != nil {
		t.Fatal(err)
	}
	identity, err := keys.Identity(&cert)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM([]byte(cert.CertificatePEM))
	return keys, cert, identity, roots
}

func TestTCPTLS(t *testing.T) {
	keys, cert, identity, roots := testIdentity(t)
	for _, mode := range []domain.TLSMode{domain.TLSTermination, domain.TLSPassthrough} {
		t.Run(string(mode), func(t *testing.T) {
			r := engine.NewWithKeys(keys)
			t.Cleanup(func() {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				if err := r.Shutdown(ctx); err != nil {
					t.Error(err)
				}
			})
			ln := listenTest(t, "127.0.0.1:0")
			cfg, addr := tcpFixture(t, ln)
			l := &cfg.Listeners[0]
			l.TLSMode = mode
			if mode == domain.TLSTermination {
				policy := domain.NewTLSPolicy()
				policy.ID, policy.Name, policy.CertificateIDs = "tls", "tls", []string{cert.ID}
				cfg.TLSPolicies = []domain.TLSPolicy{policy}
				cfg.Certificates = []domain.Certificate{cert}
				l.TLSPolicyID = &policy.ID
			}
			prepareTest(t, r, cfg).Activate()
			client := tls.Client(connectTest(t, addr), &tls.Config{RootCAs: roots, ServerName: "example.org"})
			done := make(chan error, 1)
			go func() { done <- client.Handshake() }()
			peer := acceptBackend(t, ln)
			if mode == domain.TLSPassthrough {
				secure := tls.Server(peer, &tls.Config{Certificates: []tls.Certificate{identity}})
				if err := secure.Handshake(); err != nil {
					t.Fatal(err)
				}
				peer = secure
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			transfer(t, client, peer, []byte("hello"))
			transfer(t, peer, client, []byte("world"))
			client.Close()
			peer.Close()
		})
	}
}
