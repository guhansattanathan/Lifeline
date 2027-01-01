package engine_test

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine"
)

func httpFixture(t *testing.T, backends ...net.Listener) (*config.Snapshot, string) {
	t.Helper()
	cfg, addr := tcpFixture(t, backends...)
	cfg.Listeners[0].Protocol = domain.ProtocolHTTP
	cfg.Pools[0].Protocol = domain.ProtocolHTTP
	return cfg, addr
}

func httpClient(t *testing.T) *http.Client {
	tr := &http.Transport{}
	t.Cleanup(tr.CloseIdleConnections)
	return &http.Client{Transport: tr, Timeout: 5 * time.Second}
}

func readResponse(t *testing.T, resp *http.Response, status int) string {
	t.Helper()
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != status {
		t.Fatalf("status %d body %q err %v", resp.StatusCode, data, err)
	}
	return string(data)
}

func TestHTTPKeepAlive(t *testing.T) {
	r := testRuntime(t)
	backend := func(id string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if req.Host != "example.test" || req.RequestURI != "/a%2Fb?q=x%2By" || req.Header.Get("X-Forwarded-For") != "127.0.0.1" || req.Header.Get("X-Forwarded-Proto") != "http" || req.Header.Get("X-Forwarded-Host") != "example.test" || req.Header.Get("Forwarded") != "" || req.Header.Get("X-Hop") != "" {
				t.Errorf("unexpected request: %v", req)
			}
			data, _ := io.ReadAll(req.Body)
			w.Header().Set("Connection", "X-Private")
			w.Header().Set("X-Private", "drop")
			w.WriteHeader(201)
			fmt.Fprintf(w, "%s:%s", id, data)
		}))
	}
	a, b := backend("a"), backend("b")
	defer a.Close()
	defer b.Close()
	cfg, addr := httpFixture(t, a.Listener, b.Listener)
	prepareTest(t, r, cfg).Activate()
	c := httpClient(t)
	for i, want := range []string{"a:hello", "b:hello", "a:hello"} {
		req, err := http.NewRequest("POST", "http://"+addr+"/a%2Fb?q=x%2By", strings.NewReader("hello"))
		if err != nil {
			t.Fatal(err)
		}
		req.Host = "example.test"
		req.Header.Set("X-Forwarded-For", "spoof")
		req.Header.Set("Forwarded", "for=spoof")
		req.Header.Set("Connection", "X-Hop")
		req.Header.Set("X-Hop", "drop")
		req = req.WithContext(httptrace.WithClientTrace(req.Context(), &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) {
			if i > 0 && !info.Reused {
				t.Error("client connection was replaced")
			}
		}}))
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if got := readResponse(t, resp, 201); got != want || resp.Header.Get("X-Private") != "" {
			t.Fatal(got, resp.Header)
		}
	}
	report, err := r.Report(t.Context())
	if err != nil || !report.Status.ServingTraffic || report.Traffic.TotalConnections != 1 || report.Traffic.TotalRequests != 3 || report.Traffic.BytesSent == 0 || report.Traffic.BytesReceived == 0 {
		t.Fatal(report, err)
	}
}

func TestHTTPRouting(t *testing.T) {
	r := testRuntime(t)
	a := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "default") }))
	defer a.Close()
	b := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "match") }))
	defer b.Close()
	cfg, addr := httpFixture(t, a.Listener)
	other := domain.NewBackendPool()
	other.ID, other.Protocol = "other", domain.ProtocolHTTP
	s := domain.NewBackendServer(other.ID)
	s.ID, s.Address, s.Port = "extra", "127.0.0.1", uint16(b.Listener.Addr().(*net.TCPAddr).Port)
	other.Servers = []domain.BackendServer{s}
	cfg.Pools = append(cfg.Pools, other)
	policy := domain.NewRoutingPolicy()
	policy.ID, policy.Name = "routes", "routes"
	rule := domain.NewRoutingRule(policy.ID)
	rule.ID, rule.Name, rule.Host, rule.Path, rule.Method = "one", "one", "API.TEST", "/v1", "GET"
	rule.Headers["X-Test"] = "exact"
	rule.TargetPoolID = other.ID
	prefix := domain.NewRoutingRule(policy.ID)
	prefix.ID, prefix.Name, prefix.Path, prefix.PathMatchType, prefix.Priority, prefix.TargetPoolID = "prefix", "prefix", "/v", domain.PathPrefix, 10, cfg.Pools[0].ID
	policy.Rules = []domain.RoutingRule{prefix, rule}
	cfg.RoutingPolicies = []domain.RoutingPolicy{policy}
	cfg.Listeners[0].RoutingPolicyID = &policy.ID
	prepareTest(t, r, cfg).Activate()
	c := httpClient(t)
	for _, tc := range []struct{ method, path, host, header, want string }{
		{"GET", "/v1?q=abc", "api.test:80", "exact", "match"},
		{"GET", "/v11", "api.test", "exact", "default"},
		{"POST", "/v1", "api.test", "exact", "default"},
		{"GET", "/v1", "elsewhere", "exact", "default"},
		{"GET", "/v1", "api.test", "Exact", "default"},
	} {
		req, err := http.NewRequest(tc.method, "http://"+addr+tc.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = tc.host
		req.Header.Set("x-test", tc.header)
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if got := readResponse(t, resp, 200); got != tc.want {
			t.Fatal(tc, got)
		}
	}
}

func TestHTTPProxyErrors(t *testing.T) {
	r := testRuntime(t)
	slow := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer slow.Close()
	cfg, addr := httpFixture(t, slow.Listener)
	cfg.Pools[0].ResponseTimeout = 150 * time.Millisecond
	c := httpClient(t)
	run := func(status int) {
		prepareTest(t, r, cfg).Activate()
		resp, err := c.Get("http://" + addr)
		if err != nil {
			t.Fatal(err)
		}
		if got := readResponse(t, resp, status); got != http.StatusText(status)+"\n" {
			t.Fatal(got)
		}
	}
	run(504)
	slow.Close()
	run(502)
	cfg.Pools[0].Servers = nil
	run(503)
	report, err := r.Report(t.Context())
	if err != nil || report.Traffic.TotalErrors != 3 || report.Traffic.TotalRequests != 3 {
		t.Fatal(report, err)
	}
}

func TestHTTPProxyStreaming(t *testing.T) {
	r := testRuntime(t)
	resume := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "first")
		w.(http.Flusher).Flush()
		select {
		case <-resume:
			io.WriteString(w, "last")
		case <-req.Context().Done():
		}
	}))
	defer srv.Close()
	cfg, addr := httpFixture(t, srv.Listener)
	prepareTest(t, r, cfg).Activate()
	resp, err := httpClient(t).Get("http://" + addr)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var buf [5]byte
	if _, err := io.ReadFull(resp.Body, buf[:]); err != nil || string(buf[:]) != "first" {
		t.Fatal(err)
	}
	prepareTest(t, r, cfg).Activate()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := r.Shutdown(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	close(resume)
	if got := readResponse(t, resp, 200); got != "last" {
		t.Fatal(got)
	}
}

func TestHTTPProxyUpgrade(t *testing.T) {
	r := testRuntime(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		c, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(5 * time.Second))
		io.WriteString(rw, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: echo\r\n\r\n")
		rw.Flush()
		io.Copy(c, rw.Reader)
	}))
	defer srv.Close()
	cfg, addr := httpFixture(t, srv.Listener)
	prepareTest(t, r, cfg).Activate()
	c := connectTest(t, addr)
	io.WriteString(c, "GET / HTTP/1.1\r\nHost: echo.test\r\nConnection: Upgrade\r\nUpgrade: echo\r\n\r\n")
	reader := bufio.NewReader(c)
	resp, err := http.ReadResponse(reader, nil)
	if err != nil || resp.StatusCode != 101 {
		t.Fatal(resp, err)
	}
	io.WriteString(c, "hello")
	var buf [5]byte
	if _, err := io.ReadFull(reader, buf[:]); err != nil || string(buf[:]) != "hello" {
		t.Fatal(err)
	}
	c.Close()
}

func TestHTTPSProxy(t *testing.T) {
	keys, cert, _, roots := testIdentity(t)
	r := engine.NewWithKeys(keys)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := r.Shutdown(ctx); err != nil {
			t.Error(err)
		}
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		io.WriteString(w, req.Header.Get("X-Forwarded-Proto"))
	}))
	defer srv.Close()
	cfg, addr := httpFixture(t, srv.Listener)
	policy := domain.NewTLSPolicy()
	policy.ID, policy.Name, policy.CertificateIDs = "tls", "tls", []string{cert.ID}
	cfg.TLSPolicies = []domain.TLSPolicy{policy}
	cfg.Certificates = []domain.Certificate{cert}
	cfg.Listeners[0].TLSMode, cfg.Listeners[0].TLSPolicyID = domain.TLSTermination, &policy.ID
	prepareTest(t, r, cfg).Activate()
	for _, h2 := range []bool{false, true} {
		tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, ServerName: "example.org"}, ForceAttemptHTTP2: h2}
		c := &http.Client{Transport: tr, Timeout: 5 * time.Second}
		defer c.CloseIdleConnections()
		resp, err := c.Get("https://" + addr + "/")
		if err != nil {
			t.Fatal(err)
		}
		if got := readResponse(t, resp, 200); got != "https" || (resp.ProtoMajor == 2) != h2 {
			t.Fatal(got, resp.Proto)
		}
	}
}
