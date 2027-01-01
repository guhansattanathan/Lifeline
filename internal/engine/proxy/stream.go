package proxy

import (
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// Both pumps share one inactivity deadline. A download must not time out
// just because the client hasn't sent any new data during it.
type activity struct {
	mu              sync.Mutex
	client, backend net.Conn
	idle            time.Duration
	stopped         bool
}

func (a *activity) touch() {
	if a.idle <= 0 {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.stopped {
		deadline := time.Now().Add(a.idle)
		a.client.SetDeadline(deadline)
		a.backend.SetDeadline(deadline)
	}
}

// A hard failure must unblock the other pump, including a blocked write.
func (a *activity) abort() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.stopped = true
	now := time.Now()
	a.client.SetDeadline(now)
	a.backend.SetDeadline(now)
}

type countedWriter struct {
	dst      net.Conn
	count    *atomic.Uint64
	activity *activity
}

func (w countedWriter) Write(data []byte) (int, error) {
	n, err := w.dst.Write(data)
	if n > 0 {
		w.count.Add(uint64(n))
		w.activity.touch()
	}
	return n, err
}

func pump(dst, src net.Conn, count *atomic.Uint64, a *activity) error {
	_, err := io.Copy(countedWriter{dst, count, a}, src)
	if err != nil {
		return err
	}
	// EOF only ends this direction. TCP FIN or TLS close_notify lets a peer
	// waiting for EOF generate its final response.
	if half, ok := dst.(interface{ CloseWrite() error }); ok {
		return half.CloseWrite()
	}
	return errors.ErrUnsupported
}

func relay(client, backend net.Conn, idle time.Duration, counters *Counters) error {
	a := &activity{client: client, backend: backend, idle: idle}
	a.touch()
	done := make(chan error, 1)
	go func() {
		err := pump(backend, client, &counters.Received, a)
		if err != nil {
			a.abort()
		}
		done <- err
	}()
	err := pump(client, backend, &counters.Sent, a)
	if err != nil {
		a.abort()
	}
	return errors.Join(err, <-done)
}
