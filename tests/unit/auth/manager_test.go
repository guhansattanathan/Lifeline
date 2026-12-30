package auth_test

import (
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/auth"
)

func TestGrantsAndSessions(t *testing.T) {
	now := time.Now()
	k := auth.NewKey()
	m := auth.New(k, func() time.Time { return now })
	if _, ok := m.Issue(auth.NewKey().Request()); ok {
		t.Fatal("accepted wrong key")
	}
	issue := func() string {
		req := k.Request()
		c, ok := m.Issue(req)
		if !ok {
			t.Fatal("issue failed")
		}
		if _, ok := k.Token(k.Request(), c); ok {
			t.Fatal("accepted unrelated challenge")
		}
		token, ok := k.Token(req, c)
		if !ok {
			t.Fatal("server verification failed")
		}
		return token
	}
	token := issue()
	now = now.Add(auth.LoginTTL)
	if _, ok := m.Exchange(token, ""); ok {
		t.Fatal("accepted expired login")
	}
	token = issue()
	results := make(chan string, 16)
	for range cap(results) {
		go func() { id, _ := m.Exchange(token, ""); results <- id }()
	}
	var active string
	for range cap(results) {
		if id := <-results; id != "" {
			if active != "" {
				t.Fatal("multiple exchanges succeeded")
			}
			active = id
		}
	}
	if !m.Valid(active) {
		t.Fatal("no active session")
	}
	rotated, ok := m.Exchange(issue(), active)
	if !ok || m.Valid(active) || !m.Valid(rotated) {
		t.Fatal("session rotation failed")
	}
	now = now.Add(auth.SessionTTL)
	if m.Valid(rotated) {
		t.Fatal("expired session accepted")
	}
}
