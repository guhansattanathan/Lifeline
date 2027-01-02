package health

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
)

func TestVerifiedProbes(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "HEAD" || r.RequestURI != "/ready?full=1" {
			t.Errorf("unexpected request %s %s", r.Method, r.RequestURI)
		}
		w.Header().Set("Location", "/wrong")
		w.WriteHeader(302)
	}))
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	policy := domain.NewHealthCheckPolicy(domain.ProtocolHTTP)
	policy.Method, policy.Path, policy.TLSEnabled = "HEAD", "/ready?full=1", true
	policy.ExpectedStatusCodes = []uint16{204, 302}
	p := &plan.Pool{Check: &policy, ProbeTLS: &tls.Config{RootCAs: roots}}
	v := &plan.Server{ProbeEndpoint: server.Listener.Addr().String()}
	if !probe(t.Context(), p, v) {
		t.Fatal("expected configured redirect status")
	}
	policy.ExpectedStatusCodes = []uint16{200}
	if probe(t.Context(), p, v) {
		t.Fatal("accepted unexpected status")
	}
	policy.Protocol = domain.ProtocolTCP
	if !probe(t.Context(), p, v) {
		t.Fatal("TLS handshake failed")
	}
	p.ProbeTLS = &tls.Config{RootCAs: roots, ServerName: "wrong.invalid"}
	if probe(t.Context(), p, v) {
		t.Fatal("accepted certificate with wrong name")
	}
}

type observations chan bool

func (o observations) RecordProbe(_, _ string, success bool) { o <- success }

func TestTimeoutAndStop(t *testing.T) {
	started := make(chan struct{}, 2)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { started <- struct{}{}; <-r.Context().Done() }))
	defer srv.Close()
	policy := domain.NewHealthCheckPolicy(domain.ProtocolHTTP)
	policy.Timeout = 200 * time.Millisecond
	policy.Interval = time.Hour
	cfg := &plan.Configuration{Pools: []plan.Pool{{BackendPool: domain.NewBackendPool(), Check: &policy, Servers: []plan.Server{{BackendServer: domain.NewBackendServer("p"), ProbeEndpoint: srv.Listener.Addr().String()}}}}}
	obs := make(observations, 2)
	scheduler := NewScheduler()
	run := scheduler.Start(cfg, obs)
	select {
	case success := <-obs:
		if success {
			t.Fatal("timeout counted as success")
		}
	case <-time.After(4 * time.Second):
		t.Fatal("probe not timed out")
	}
	<-run.Stop()
	select {
	case <-started:
	default:
		t.Fatal("probe did not reach server")
	}
	policy.Timeout = time.Hour
	run = scheduler.Start(cfg, obs)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		run.Stop()
		t.Fatal("probe not started")
	}
	select {
	case <-run.Stop():
	case <-time.After(3 * time.Second):
		t.Fatal("probe not canceled")
	}
	if len(obs) != 0 {
		t.Fatal("cancellation reported as failure")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if probe(ctx, &cfg.Pools[0], &cfg.Pools[0].Servers[0]) {
		t.Fatal("started canceled probe")
	}
}
