package affinity

import (
	"net/http"
	"net/netip"
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func TestFixedTTL(t *testing.T) {
	policy := domain.NewAffinityPolicy()
	policy.TTL = time.Second
	table := New(&policy)
	ip := netip.MustParseAddr("192.0.2.1")
	key, _ := table.Key(ip, nil)
	other, _ := table.Key(netip.AddrFrom16(ip.As16()), nil)
	if key != other {
		t.Fatal("mapped IPv4 was treated as another client")
	}
	if _, ok := table.Key(netip.Addr{}, nil); ok {
		t.Fatal("empty IP accepted")
	}
	now := time.Now()
	a := table.Bind(key, "one", "one:80", now)
	if table.Lookup(key, now.Add(time.Millisecond)) != a {
		t.Fatal("missing binding")
	}
	if table.Lookup(key, now.Add(policy.TTL)) != nil {
		t.Fatal("expired binding")
	}
	b := table.Bind(key, "two", "two:80", now)
	table.Forget(a)
	if table.Lookup(key, now) != b {
		t.Fatal("late error cleared new binding")
	}
	table.Forget(b)
	if len(table.entries) != 0 || table.order.Len() != 0 {
		t.Fatal("stale entry")
	}
}

func TestCookie(t *testing.T) {
	p := domain.NewAffinityPolicy()
	p.Type = domain.AffinityCookie
	p.CookieSameSite = domain.SameSiteNone
	p.TTL = 1500 * time.Millisecond
	table := New(&p)
	b := table.Bind("forged", "private", "10.0.0.1:80", time.Now())
	if b.Key == "forged" || b.Key == "" {
		t.Fatal("accepted caller token")
	}
	resp := &http.Response{Header: make(http.Header)}
	resp.Header.Add("Set-Cookie", "app=value; Path=/")
	resp.Header.Add("Set-Cookie", p.CookieName+"=backend")
	Apply(resp.Header, &p, b.Key)
	cookies := resp.Cookies()
	if len(cookies) != 2 || cookies[0].Name != "app" {
		t.Fatal(cookies)
	}
	c := cookies[1]
	if c.Value != b.Key || !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteNoneMode || c.Path != "/" || c.MaxAge != 2 {
		t.Fatal(c)
	}
	req := &http.Request{Header: make(http.Header)}
	req.Header.Add("Cookie", "app=one; "+p.CookieName+"="+c.Value)
	if Token(req, p.CookieName) != c.Value {
		t.Fatal("missing token")
	}
	req.Header.Add("Cookie", p.CookieName+"=spoof")
	if Token(req, p.CookieName) != "" {
		t.Fatal("duplicate token accepted")
	}
	Strip(req.Header, p.CookieName)
	if req.Header.Get("Cookie") != "app=one" {
		t.Fatal(req.Header)
	}
}
