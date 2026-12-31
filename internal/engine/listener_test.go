package engine

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
)

func testRuntime(t *testing.T) *Runtime {
	t.Helper()
	r := New()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := r.Shutdown(ctx); err != nil {
			t.Error(err)
		}
	})
	return r
}

func listenTest(t *testing.T, address string) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp4", address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	return ln
}

func loopbackSnapshot(t *testing.T) *config.Snapshot {
	t.Helper()
	ln := listenTest(t, "127.0.0.1:0")
	defer ln.Close()
	cfg := testSnapshot()
	cfg.Listeners[0].BindAddress = "127.0.0.1"
	cfg.Listeners[0].Port = uint16(ln.Addr().(*net.TCPAddr).Port)
	return cfg
}

func prepareTest(t *testing.T, r *Runtime, cfg *config.Snapshot) config.PreparedConfig {
	t.Helper()
	p, err := r.Prepare(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func connectTest(t *testing.T, addr string) net.Conn {
	t.Helper()
	c, err := net.DialTimeout("tcp", addr, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	if err := c.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	return c
}

func expectByte(t *testing.T, c net.Conn, want byte) {
	t.Helper()
	var buf [1]byte
	if _, err := io.ReadFull(c, buf[:]); err != nil || buf[0] != want {
		t.Fatalf("read %q, %v; want %q", buf, err, want)
	}
}

func expectClosed(t *testing.T, c net.Conn) {
	t.Helper()
	var b [1]byte
	_, err := c.Read(b[:])
	var ne net.Error
	if err == nil || (errors.As(err, &ne) && ne.Timeout()) {
		t.Fatalf("expected connection close, got %v", err)
	}
}

func TestListenerStaging(t *testing.T) {
	r := testRuntime(t)
	cfg := loopbackSnapshot(t)
	addr := endpoint("127.0.0.1", cfg.Listeners[0].Port)
	p := prepareTest(t, r, cfg)
	for _, s := range r.listeners.sockets {
		if s.started {
			t.Fatal("accept before commit")
		}
	}
	p.Discard()
	listenTest(t, addr).Close()

	occupied := listenTest(t, "127.0.0.1:0")
	bad := cfg.Clone()
	second := bad.Listeners[0]
	second.ID = "second"
	second.Port = uint16(occupied.Addr().(*net.TCPAddr).Port)
	bad.Listeners = append(bad.Listeners, second)
	stage(t, r, "previous").Activate()
	if next, err := r.Prepare(t.Context(), bad); err == nil || next != nil {
		t.Fatal("occupied binding was accepted")
	}
	listenTest(t, addr).Close()
	if report, err := r.Report(t.Context()); err != nil || report.Status.InstanceName != "previous" {
		t.Fatal(report, err)
	}

	prepareTest(t, r, cfg).Activate()
	prepareTest(t, r, cfg).Discard()
	expectClosed(t, connectTest(t, addr))
	report, err := r.Report(t.Context())
	if err != nil || report.Status.ServingTraffic || report.Traffic.TotalConnections != 1 {
		t.Fatal(report, err)
	}
	cfg.Listeners[0].IsEnabled = false
	prepareTest(t, r, cfg).Activate()
	if len(r.listeners.sockets) != 0 {
		t.Fatal("disabled socket retained")
	}
}

func TestListenerReloadAndDrain(t *testing.T) {
	r := testRuntime(t)
	r.listeners.serve = func(c net.Conn, l *compiledListener) {
		c.SetDeadline(time.Now().Add(10 * time.Second))
		c.Write([]byte(l.Default.Name))
		var b [1]byte
		if _, err := c.Read(b[:]); err == nil {
			c.Write([]byte(l.Default.Name))
		}
	}
	cfg := loopbackSnapshot(t)
	cfg.Pools[0].Name = "A"
	cfg.Listeners[0].MaxConnections = 1
	addr := endpoint("127.0.0.1", cfg.Listeners[0].Port)
	prepareTest(t, r, cfg).Activate()
	key := binding{"tcp4", addr}
	original := r.listeners.sockets[key]
	first := connectTest(t, addr)
	expectByte(t, first, 'A')
	expectClosed(t, connectTest(t, addr))

	cfg.Pools[0].Name = "B"
	cfg.Listeners[0].MaxConnections = 2
	prepareTest(t, r, cfg).Activate()
	if original == nil || original != r.listeners.sockets[key] {
		t.Fatal("socket replaced on reload")
	}
	second := connectTest(t, addr)
	expectByte(t, second, 'B')
	report, err := r.Report(t.Context())
	if err != nil || report.Traffic.ActiveConnections != 2 {
		t.Fatal(report, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := r.Shutdown(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if c, err := net.DialTimeout("tcp4", addr, time.Second); err == nil {
		c.Close()
		t.Fatal("still accepting after shutdown")
	}
	first.Write([]byte{1})
	expectByte(t, first, 'A')
	second.Close()
}

func TestDualStackBindings(t *testing.T) {
	l := compiledListener{Listener: testSnapshot().Listeners[0], Network: "tcp"}
	got := bindings(&l)
	if len(got) != 2 || got[0] != (binding{"tcp4", "0.0.0.0:80"}) || got[1] != (binding{"tcp6", "[::]:80"}) {
		t.Fatal(got)
	}
}

func TestShutdownReleasesPendingBindings(t *testing.T) {
	r := testRuntime(t)
	cfg := loopbackSnapshot(t)
	prepareTest(t, r, cfg).Activate()
	pending := prepareTest(t, r, cfg)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := r.Shutdown(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	addr := endpoint("127.0.0.1", cfg.Listeners[0].Port)
	ln := listenTest(t, addr)
	pending.Activate()
	if len(r.listeners.sockets) != 0 {
		t.Fatal("late activation reopened socket")
	}
	ln.Close()
}
