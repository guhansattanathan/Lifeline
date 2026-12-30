// Package auth implements single-owner local login and in-memory sessions.
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"sync"
	"time"
)

const (
	LoginTTL   = 30 * time.Second
	SessionTTL = 8 * time.Hour
)

type Key [32]byte

func NewKey() (k Key) { rand.Read(k[:]); return }

func (k Key) sign(label, value string) string {
	mac := hmac.New(sha256.New, k[:])
	mac.Write([]byte(label + ":" + value))
	return hex.EncodeToString(mac.Sum(nil))
}

type Request struct{ Nonce, Proof string }
type Challenge struct{ Nonce, Proof string }

// Request proves possession of the local key without transmitting it.
func (k Key) Request() Request {
	n := rand.Text()
	return Request{n, k.sign("client", n)}
}

// Token authenticates the server's response to this specific CLI invocation.
// Only the derived one-time token is passed to the browser.
func (k Key) Token(req Request, c Challenge) (string, bool) {
	if !hmac.Equal([]byte(c.Proof), []byte(k.sign("server", req.Nonce+":"+c.Nonce))) {
		return "", false
	}
	return k.sign("login", c.Nonce), true
}

type Manager struct {
	key               Key
	now               func() time.Time
	mu                sync.Mutex
	pending, sessions map[string]time.Time
}

func New(key Key, now func() time.Time) *Manager {
	return &Manager{key: key, now: now, pending: make(map[string]time.Time), sessions: make(map[string]time.Time)}
}

func prune(entries map[string]time.Time, now time.Time) {
	for id, expires := range entries {
		if !now.Before(expires) {
			delete(entries, id)
		}
	}
}

func (m *Manager) Issue(req Request) (Challenge, bool) {
	if req.Nonce == "" || !hmac.Equal([]byte(req.Proof), []byte(m.key.sign("client", req.Nonce))) {
		return Challenge{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	prune(m.pending, now)
	if len(m.pending) >= 64 {
		return Challenge{}, false
	}
	nonce := rand.Text()
	m.pending[m.key.sign("login", nonce)] = now.Add(LoginTTL)
	return Challenge{nonce, m.key.sign("server", req.Nonce+":"+nonce)}, true
}

// Exchange consumes a grant exactly once and rotates any existing browser session.
func (m *Manager) Exchange(token, previous string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	prune(m.pending, now)
	if _, ok := m.pending[token]; !ok {
		return "", false
	}
	delete(m.pending, token)
	delete(m.sessions, previous)
	prune(m.sessions, now)
	id := rand.Text()
	m.sessions[id] = now.Add(SessionTTL)
	return id, true
}

func (m *Manager) Valid(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.now().Before(m.sessions[id]) {
		delete(m.sessions, id)
		return false
	}
	return true
}

func (m *Manager) Revoke(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, id)
}
