// Package affinity maintains bounded, pool-local session associations.
// The backend manager serializes table access with capacity reservations.
package affinity

import (
	"container/list"
	"crypto/rand"
	"net/netip"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

// Fixed lifetimes keep expiration in insertion order. The oldest session is
// evicted at capacity, without a timer or goroutine per session.
const maxSessions = 65536

type Table struct {
	policy  domain.AffinityPolicy
	entries map[string]*list.Element
	order   list.List
}

type Binding struct {
	Key, ServerID, Endpoint string
	expires                 time.Time
}

func New(p *domain.AffinityPolicy) *Table {
	if p == nil || !p.IsEnabled {
		return nil
	}
	return &Table{policy: *p, entries: make(map[string]*list.Element)}
}

// Compatible ignores display metadata, but never silently extends a session
// after a TTL or cookie policy change.
func (t *Table) Compatible(other *Table) bool {
	if t == nil || other == nil {
		return false
	}
	a, b := t.policy, other.policy
	return a.ID == b.ID && a.Type == b.Type && a.TTL == b.TTL && a.CookieName == b.CookieName && a.CookieSecure == b.CookieSecure && a.CookieHTTPOnly == b.CookieHTTPOnly && a.CookieSameSite == b.CookieSameSite
}

// Key returns a lookup key, or an empty string for a new cookie session.
// Missing client addresses never share a source-IP association.
func (t *Table) Key(ip netip.Addr, cookie *string) (string, bool) {
	if t == nil {
		return "", false
	}
	if t.policy.Type == domain.AffinityCookie {
		if cookie == nil {
			return "", false
		}
		return *cookie, true
	}
	if !ip.IsValid() {
		return "", false
	}
	return ip.Unmap().String(), true
}

func (t *Table) remove(e *list.Element) {
	delete(t.entries, e.Value.(*Binding).Key)
	t.order.Remove(e)
}

func (t *Table) Lookup(key string, now time.Time) *Binding {
	for e := t.order.Front(); e != nil && !now.Before(e.Value.(*Binding).expires); e = t.order.Front() {
		t.remove(e)
	}
	if e := t.entries[key]; e != nil {
		return e.Value.(*Binding)
	}
	return nil
}

// Bind always generates a fresh cookie on a miss. Never adopt a token supplied
// by the client, or encode internal backend names or addresses in a cookie.
func (t *Table) Bind(key, id, endpoint string, now time.Time) *Binding {
	if e := t.entries[key]; e != nil {
		t.remove(e)
	}
	if t.policy.Type == domain.AffinityCookie {
		key = rand.Text()
	}
	if len(t.entries) >= maxSessions {
		t.remove(t.order.Front())
	}
	b := &Binding{Key: key, ServerID: id, Endpoint: endpoint, expires: now.Add(t.policy.TTL)}
	t.entries[key] = t.order.PushBack(b)
	return b
}

// Forget only invalidates the exact assignment that failed. Another request
// may already have replaced it while the original connection was dialing.
func (t *Table) Forget(b *Binding) {
	if e := t.entries[b.Key]; e != nil && e.Value == b {
		t.remove(e)
	}
}
