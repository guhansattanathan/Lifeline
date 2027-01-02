package engine_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/control/monitor"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine"
)

func attachCheck(cfg *config.Snapshot, protocol domain.Protocol) *domain.HealthCheckPolicy {
	check := domain.NewHealthCheckPolicy(protocol)
	check.ID, check.Name = "check", "check"
	check.Interval, check.Timeout = 40*time.Millisecond, time.Second
	check.HealthyThreshold, check.UnhealthyThreshold = 2, 2
	check.PassiveEnabled = false
	cfg.HealthCheckPolicies = []domain.HealthCheckPolicy{check}
	cfg.Pools[0].HealthCheckPolicyID = &check.ID
	return &cfg.HealthCheckPolicies[0]
}

func waitHealth(t *testing.T, r *engine.Runtime, want string) monitor.Report {
	t.Helper()
	limit := time.Now().Add(5 * time.Second)
	for {
		report, err := r.Report(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if report.Pools[0].Servers[0].Health == want {
			return report
		}
		if time.Now().After(limit) {
			t.Fatalf("waiting for %s: %+v", want, report)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestActiveHTTPFailover(t *testing.T) {
	r := testRuntime(t)
	var down atomic.Bool
	var probes atomic.Int64
	backend := func(name string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if req.URL.Path == "/ready" {
				probes.Add(1)
				if name == "primary" && down.Load() {
					w.WriteHeader(503)
				} else {
					w.WriteHeader(204)
				}
				return
			}
			io.WriteString(w, name)
		}))
	}
	a, b := backend("primary"), backend("backup")
	defer a.Close()
	defer b.Close()
	cfg, addr := httpFixture(t, a.Listener, b.Listener)
	cfg.Pools[0].Servers[1].IsBackup = true
	check := attachCheck(cfg, domain.ProtocolHTTP)
	check.Path = "/ready"
	check.ExpectedStatusCodes = []uint16{204}
	prepared := prepareTest(t, r, cfg)
	time.Sleep(2 * check.Interval)
	prepared.Discard()
	if probes.Load() != 0 {
		t.Fatal("staged probes ran before activation")
	}
	prepareTest(t, r, cfg).Activate()
	report := waitHealth(t, r, "healthy")
	if report.Traffic.TotalRequests != 0 || report.Traffic.TotalConnections != 0 || !report.Status.ServingTraffic {
		t.Fatal(report)
	}
	client := httpClient(t)
	get := func(want string) {
		t.Helper()
		resp, err := client.Get("http://" + addr)
		if err != nil {
			t.Fatal(err)
		}
		if got := readResponse(t, resp, 200); got != want {
			t.Fatalf("got %q want %q", got, want)
		}
	}
	get("primary")
	down.Store(true)
	report = waitHealth(t, r, "unhealthy")
	if !report.Pools[0].UsingBackup {
		t.Fatal(report)
	}
	get("backup")
	down.Store(false)
	report = waitHealth(t, r, "healthy")
	if report.Pools[0].UsingBackup {
		t.Fatal(report)
	}
	get("primary")
	cfg.Pools[0].Name = "renamed"
	prepareTest(t, r, cfg).Activate()
	report, err := r.Report(t.Context())
	if err != nil || report.Pools[0].Servers[0].Health != "healthy" {
		t.Fatal("reload lost health", report, err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := r.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestTCPProbePortOverride(t *testing.T) {
	r := testRuntime(t)
	target := listenTest(t, "127.0.0.1:0")
	probes := listenTest(t, "127.0.0.1:0")
	cfg, addr := tcpFixture(t, target)
	check := attachCheck(cfg, domain.ProtocolTCP)
	port := uint16(probes.Addr().(*net.TCPAddr).Port)
	check.Port = &port
	prepareTest(t, r, cfg).Activate()
	waitHealth(t, r, "healthy")
	client := connectTest(t, addr)
	peer := acceptBackend(t, target)
	transfer(t, client, peer, []byte("ready"))
	probes.Close()
	waitHealth(t, r, "unhealthy")
	expectClosed(t, connectTest(t, addr))
	transfer(t, peer, client, []byte("still open"))
}

func TestPassiveHTTPRecovery(t *testing.T) {
	r := testRuntime(t)
	var down atomic.Bool
	down.Store(true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if down.Load() {
			w.WriteHeader(502)
		} else {
			w.WriteHeader(200)
		}
	}))
	defer srv.Close()
	cfg, addr := httpFixture(t, srv.Listener)
	check := attachCheck(cfg, domain.ProtocolHTTP)
	check.ActiveEnabled, check.PassiveEnabled = false, true
	check.Interval = 400 * time.Millisecond
	prepareTest(t, r, cfg).Activate()
	client := httpClient(t)
	get := func(code int) {
		resp, err := client.Get("http://" + addr)
		if err != nil {
			t.Fatal(err)
		}
		readResponse(t, resp, code)
	}
	get(502)
	get(502)
	waitHealth(t, r, "unhealthy")
	get(503)
	down.Store(false)
	time.Sleep(check.Interval)
	get(200)
	get(200)
	waitHealth(t, r, "healthy")
}
