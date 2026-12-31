package engine_test

import (
	"context"
	"errors"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine"
)

func testRuntime(t *testing.T) *engine.Runtime {
	t.Helper()
	r := engine.New()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := r.Shutdown(ctx); err != nil {
			t.Error(err)
		}
	})
	return r
}

func loopbackSnapshot(t *testing.T) *config.Snapshot {
	t.Helper()
	ln := listenTest(t, "127.0.0.1:0")
	defer ln.Close()
	pool := domain.NewBackendPool()
	pool.ID, pool.Protocol = "test", domain.ProtocolTCP
	l := domain.NewListener()
	l.ID, l.DefaultPoolID, l.Protocol = "front", pool.ID, pool.Protocol
	l.BindAddress, l.Port = "127.0.0.1", uint16(ln.Addr().(*net.TCPAddr).Port)
	return &config.Snapshot{Settings: domain.NewGlobalSettings(), Pools: []domain.BackendPool{pool}, Listeners: []domain.Listener{l}}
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

func prepareTest(t *testing.T, r *engine.Runtime, cfg *config.Snapshot) config.PreparedConfig {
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
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(int(cfg.Listeners[0].Port)))
	p := prepareTest(t, r, cfg)
	p.Discard()
	listenTest(t, addr).Close()

	occupied := listenTest(t, "127.0.0.1:0")
	bad := cfg.Clone()
	second := bad.Listeners[0]
	second.ID = "second"
	second.Port = uint16(occupied.Addr().(*net.TCPAddr).Port)
	bad.Listeners = append(bad.Listeners, second)
	previous := &config.Snapshot{Settings: domain.NewGlobalSettings()}
	previous.Settings.InstanceName = "previous"
	prepareTest(t, r, previous).Activate()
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
	if c, err := net.DialTimeout("tcp4", addr, time.Second); err == nil {
		c.Close()
		t.Fatal("disabled socket retained")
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
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(int(cfg.Listeners[0].Port)))
	ln := listenTest(t, addr)
	pending.Activate()
	ln.Close()
}
