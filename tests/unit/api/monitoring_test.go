package api_test

import (
	"encoding/json"
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/control/monitor"
	"github.com/guhansattanathan/LifelineLB/internal/control/store/sqlite"
	"github.com/guhansattanathan/LifelineLB/internal/engine/mock"
)

func TestRuntimeMonitoring(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "monitor.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	runtime := mock.New()
	manager := config.NewManagerWithRuntime(db, runtime)
	c := connect(t, manager)
	const status = "/api/v1/status"
	const stats = "/api/v1/stats"
	const metrics = "/api/v1/metrics"
	c.call("GET", status, "", 503)
	if err := manager.Load(t.Context()); err != nil {
		t.Fatal(err)
	}
	c.call("POST", status, "{}", 405)
	c.call("GET", poolsPath+"/missing/health", "", 404)
	c.call("PATCH", settingsPath, `{"instance_name":"demo"}`, 200)
	pool := c.call("POST", poolsPath, `{"name":"web","protocol":"http"}`, 201)
	health := pool + "/health"
	check := func(want string, healthy int, backup bool) {
		t.Helper()
		var got struct {
			Source string `json:"source"`
			monitor.Pool
		}
		body := c.call("GET", health, "", 200)
		if json.Unmarshal([]byte(body), &got) != nil || got.Source != "mock" || got.ID != path.Base(pool) || got.Health != want || got.HealthyServers != healthy || got.UsingBackup != backup {
			t.Fatal(body)
		}
	}
	check("empty", 0, false)
	primary := c.call("POST", pool+"/servers", `{"name":"one","address":"one.local","port":80}`, 201)
	standby := c.call("POST", pool+"/servers", `{"name":"two","address":"two.local","port":80,"is_backup":true}`, 201)
	c.call("POST", "/api/v1/listeners", fmt.Sprintf(`{"name":"public","protocol":"http","port":8080,"default_pool_id":%q}`, path.Base(pool)), 201)
	check("healthy", 2, false)
	runtime.SetUnhealthy(path.Base(primary), true)
	check("degraded", 1, true)
	c.call("PATCH", standby, `{"is_enabled":false}`, 200)
	check("unavailable", 0, false)
	c.call("PATCH", pool, `{"is_enabled":false}`, 200)
	check("disabled", 0, false)
	c.call("PATCH", pool, `{"is_enabled":true}`, 200)
	c.call("PATCH", pool, `{"is_enabled":false,"protocol":"tcp"}`, 422)
	check("unavailable", 0, false)
	runtime.SetUnhealthy(path.Base(primary), false)
	check("healthy", 1, false)
	traffic := monitor.Traffic{ActiveConnections: 3, TotalConnections: 8, TotalRequests: 50, TotalErrors: 1, BytesReceived: 1000, BytesSent: 2500}
	runtime.SetTraffic(traffic)
	before := c.call("GET", auditPath, "", 200)
	var state monitor.Status
	if err := json.Unmarshal([]byte(c.call("GET", status, "", 200)), &state); err != nil || state.Source != "mock" || state.InstanceName != "demo" || state.ServingTraffic || state.EnabledListeners != 1 || state.BackendPools != 1 || state.BackendServers != 2 || state.StartedAt.IsZero() {
		t.Fatal(state, err)
	}
	var totals monitor.Traffic
	body := c.call("GET", stats, "", 200)
	if !strings.Contains(body, `"source":"mock"`) || json.Unmarshal([]byte(body), &totals) != nil || totals != traffic {
		t.Fatal(body)
	}
	for _, endpoint := range []string{metrics, "/metrics"} {
		res, err := c.client.Get(c.base + endpoint)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/plain; version=0.0.4") {
			t.Fatal(res.Status, res.Header)
		}
		body = c.call("GET", endpoint, "", 200)
		for _, sample := range []string{`lifeline_requests_total{source="mock"} 50`, `lifeline_active_connections{source="mock"} 3`, `server_id="` + path.Base(primary) + `"} 1`, `server_id="` + path.Base(standby) + `"} 0`} {
			if !strings.Contains(body, sample) {
				t.Fatalf("missing %s in %s", sample, body)
			}
		}
	}
	if c.call("GET", auditPath, "", 200) != before {
		t.Fatal("successful polling wrote audit entries")
	}
	c.call("PATCH", settingsPath, `{"metrics_enabled":false}`, 200)
	c.call("GET", "/metrics", "", 404)
	c.call("GET", stats, "", 200)
	c.client.Jar = nil
	for _, endpoint := range []string{status, stats, health, metrics, "/metrics"} {
		c.call("GET", endpoint, "", 401)
	}
	if got := c.call("GET", "/api/v1/health", "", 200); got != `{"status":"ok"}` {
		t.Fatal(got)
	}
}
