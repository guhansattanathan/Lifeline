package engine_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func attachAffinity(cfg *config.Snapshot, kind domain.AffinityType) {
	p := domain.NewAffinityPolicy()
	p.ID, p.Name, p.Type = "sticky", "Sticky", kind
	p.CookieName, p.CookieSecure, p.CookieSameSite = "stick", false, domain.SameSiteStrict
	cfg.AffinityPolicies = []domain.AffinityPolicy{p}
	cfg.Pools[0].AffinityPolicyID = &p.ID
}

func TestTCPSourceAffinity(t *testing.T) {
	r := testRuntime(t)
	a, b := listenTest(t, "127.0.0.1:0"), listenTest(t, "127.0.0.1:0")
	cfg, addr := tcpFixture(t, a, b)
	attachAffinity(cfg, domain.AffinitySourceIP)
	prepareTest(t, r, cfg).Activate()
	for range 2 {
		client := connectTest(t, addr)
		server := acceptBackend(t, a)
		transfer(t, client, server, []byte("same peer"))
		client.Close()
		server.Close()
	}
	cfg.Pools[0].Servers[0].IsEnabled = false
	prepareTest(t, r, cfg).Activate()
	client := connectTest(t, addr)
	server := acceptBackend(t, b)
	transfer(t, client, server, []byte("reassigned"))
}

func TestHTTPCookieAffinity(t *testing.T) {
	r := testRuntime(t)
	backend := func(name string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if req.Header.Get("Cookie") != "app=original" {
				t.Errorf("backend saw %q", req.Header.Get("Cookie"))
			}
			w.Header().Add("Set-Cookie", "app=updated; Path=/")
			w.Header().Add("Set-Cookie", "stick=backend; Path=/")
			io.WriteString(w, name)
		}))
	}
	a, b := backend("a"), backend("b")
	defer a.Close()
	defer b.Close()
	cfg, addr := httpFixture(t, a.Listener, b.Listener)
	attachAffinity(cfg, domain.AffinityCookie)
	prepareTest(t, r, cfg).Activate()
	c := httpClient(t)
	get := func(token, want string, issue bool) string {
		t.Helper()
		req, err := http.NewRequest("GET", "http://"+addr+"/", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(&http.Cookie{Name: "app", Value: "original"})
		if token != "" {
			req.AddCookie(&http.Cookie{Name: "stick", Value: token})
		}
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if got := readResponse(t, resp, 200); got != want {
			t.Fatalf("want %s got %s", want, got)
		}
		cookies := resp.Cookies()
		if len(cookies) == 0 || cookies[0].Name != "app" || cookies[0].Value != "updated" {
			t.Fatal(cookies)
		}
		if !issue {
			if len(cookies) != 1 {
				t.Fatalf("unexpected replacement: %v", cookies)
			}
			return token
		}
		if len(cookies) != 2 {
			t.Fatal(cookies)
		}
		v := cookies[1]
		if v.Name != "stick" || v.Value == token || v.Value == "backend" || !v.HttpOnly || v.Secure || v.SameSite != http.SameSiteStrictMode || v.MaxAge != 1800 {
			t.Fatal(v)
		}
		return v.Value
	}
	first := get("", "a", true)
	get(first, "a", false)
	cfg.Pools[0].Name = "renamed"
	prepareTest(t, r, cfg).Activate()
	get(first, "a", false)
	second := get("forged", "b", true)
	get(second, "b", false)
	cfg.Pools[0].Servers[0].IsEnabled = false
	prepareTest(t, r, cfg).Activate()
	replacement := get(first, "b", true)
	get(replacement, "b", false)
}

func TestHTTPSourceAffinityAndExpiry(t *testing.T) {
	r := testRuntime(t)
	a := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "a") }))
	b := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "b") }))
	defer a.Close()
	defer b.Close()
	cfg, addr := httpFixture(t, a.Listener, b.Listener)
	attachAffinity(cfg, domain.AffinitySourceIP)
	cfg.AffinityPolicies[0].TTL = time.Second
	prepareTest(t, r, cfg).Activate()
	c := httpClient(t)
	for i, want := range []string{"a", "a", "b"} {
		if i == 2 {
			time.Sleep(time.Second)
		}
		req, err := http.NewRequest("GET", "http://"+addr+"/", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Forwarded-For", []string{"192.0.2.1", "192.0.2.2", "192.0.2.1"}[i])
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if got := readResponse(t, resp, 200); got != want {
			t.Fatal(got)
		}
	}
}
