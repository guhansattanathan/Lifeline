package cmd_test

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guhansattanathan/LifelineLB/internal/cli"
	"github.com/guhansattanathan/LifelineLB/internal/control/api"
	"github.com/guhansattanathan/LifelineLB/internal/control/auth"
)

func TestDashboardFlow(t *testing.T) {
	key := auth.NewKey()
	path := filepath.Join(t.TempDir(), "lifeline", "owner.key")
	if err := cli.SaveKey(path, key); err != nil {
		t.Fatal(err)
	}
	loaded, err := cli.LoadKey(path)
	if err != nil || loaded != key {
		t.Fatal("owner key round trip failed", err)
	}
	srv := api.NewServerWithKey(key)
	server := httptest.NewServer(srv.Handler)
	defer server.Close()
	if _, err := cli.DashboardURL(server.URL, auth.NewKey()); err == nil {
		t.Fatal("accepted another owner")
	}
	link, err := cli.DashboardURL(server.URL, loaded)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(link)
	if err != nil || u.Fragment == "" || u.RequestURI() != "/dashboard" {
		t.Fatal("invalid browser link")
	}
	do := func(method, path, body, origin string, c *http.Cookie, status int) *http.Response {
		t.Helper()
		req, err := http.NewRequest(method, server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Lifeline-Request", "1")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if c != nil {
			req.AddCookie(c)
		}
		res, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != status {
			t.Fatalf("%s %s got %d want %d", method, path, res.StatusCode, status)
		}
		return res
	}
	const prefix = "/api/v1/auth/"
	login := `{"token":"` + u.Fragment + `"}`
	do("GET", "/dashboard", "", "", nil, 200)
	do("GET", prefix+"session", "", "", nil, 401)
	do("POST", prefix+"login", login, "http://127.0.0.1:3333", nil, 403)
	res := do("POST", prefix+"login", login, server.URL, nil, 204)
	if len(res.Cookies()) != 1 {
		t.Fatal("missing cookie")
	}
	cookie := res.Cookies()[0]
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/api/v1/" || cookie.MaxAge <= 0 {
		t.Fatal("bad cookie settings")
	}
	do("POST", prefix+"login", login, server.URL, nil, 401)
	do("GET", prefix+"session", "", "", cookie, 200)
	do("POST", prefix+"logout", "{}", "https://example.org", cookie, 403)
	do("POST", prefix+"logout", "{}", server.URL, cookie, 204)
	do("GET", prefix+"session", "", "", cookie, 401)
}

func TestOccupiedPort(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	srv := api.NewServer()
	srv.Addr = ln.Addr().String()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := cli.Run(ctx, srv, func() error { t.Fatal("attempted to replace key"); return nil }); err == nil {
		t.Fatal("unexpected successful bind")
	}
}
