package listener

import (
	"errors"
	"net"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
)

func (r *Manager) accept(s *managedSocket) {
	defer func() { r.mu.Lock(); defer r.mu.Unlock(); r.doneLocked() }()
	var retry time.Duration
	for {
		conn, err := s.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			// Back off on resource exhaustion without delaying shutdown.
			retry = min(max(5*time.Millisecond, retry*2), time.Second)
			select {
			case <-s.stopped:
				return
			case <-time.After(retry):
				continue
			}
		}
		retry = 0
		r.mu.Lock()
		l := s.current
		handler := r.serve
		if l == nil || r.closing || (l.MaxConnections != 0 && r.connections[l.ID] >= uint64(l.MaxConnections)) {
			r.mu.Unlock()
			conn.Close()
			continue
		}
		r.total++
		if handler == nil {
			r.mu.Unlock()
			conn.Close()
			continue
		}
		r.connections[l.ID]++
		r.work++
		r.mu.Unlock()
		go r.dispatch(conn, l, handler)
	}
}

func (r *Manager) dispatch(conn net.Conn, l *plan.Listener, handler func(net.Conn, *plan.Listener)) {
	defer func() {
		conn.Close()
		r.mu.Lock()
		r.connections[l.ID]--
		if r.connections[l.ID] == 0 {
			delete(r.connections, l.ID)
		}
		r.doneLocked()
		r.mu.Unlock()
	}()
	handler(conn, l)
}
