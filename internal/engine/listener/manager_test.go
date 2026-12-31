package listener

import (
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
)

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

func TestListenerReloadAndDrain(t *testing.T) {
	r := New(func(c net.Conn, l *plan.Listener) {
		c.SetDeadline(time.Now().Add(10 * time.Second))
		c.Write([]byte(l.Default.Name))
		var b [1]byte
		if _, err := c.Read(b[:]); err == nil {
			c.Write([]byte(l.Default.Name))
		}
	})
	t.Cleanup(func() {
		select {
		case <-r.Stop():
		case <-time.After(5 * time.Second):
			t.Error("manager failed to drain")
		}
	})
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	publish := func(name string, limit uint32) {
		pool := &plan.Pool{BackendPool: domain.BackendPool{Name: name}}
		cfg := &plan.Configuration{Listeners: []plan.Listener{{Listener: domain.Listener{ID: "demo", IsEnabled: true, MaxConnections: limit}, Default: pool, Network: "tcp4", Endpoint: addr}}}
		p, err := r.Prepare(t.Context(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		for s := range p.sockets {
			if name == "A" && s.started {
				t.Fatal("accept before commit")
			}
		}
		p.Activate()
	}
	publish("A", 1)
	key := binding{"tcp4", addr}
	original := r.sockets[key]
	first := connectTest(t, addr)
	expectByte(t, first, 'A')
	expectClosed(t, connectTest(t, addr))

	publish("B", 2)
	if original == nil || original != r.sockets[key] {
		t.Fatal("socket replaced on reload")
	}
	second := connectTest(t, addr)
	expectByte(t, second, 'B')

	if active, _ := r.Connections(); active != 2 {
		t.Fatal(active)
	}
	select {
	case <-r.Stop():
		t.Fatal("returned before draining")
	default:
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
	l := plan.Listener{Listener: domain.Listener{Port: 80}, Network: "tcp"}
	got := bindings(&l)
	if len(got) != 2 || got[0] != (binding{"tcp4", "0.0.0.0:80"}) || got[1] != (binding{"tcp6", "[::]:80"}) {
		t.Fatal(got)
	}
}
