package api_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guhansattanathan/LifelineLB/internal/cli"
	"github.com/guhansattanathan/LifelineLB/internal/control/api"
	"github.com/guhansattanathan/LifelineLB/internal/control/auth"
	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/control/keystore"
	"github.com/guhansattanathan/LifelineLB/internal/control/store/sqlite"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

const settingsPath = "/api/v1/settings"
const poolsPath = "/api/v1/backend-pools"

type managementClient struct {
	t      *testing.T
	client *http.Client
	base   string
}

func (c managementClient) call(method, path, body string, status int) string {
	c.t.Helper()
	r, err := http.NewRequest(method, c.base+path, strings.NewReader(body))
	if err != nil {
		c.t.Fatal(err)
	}
	r.Header.Set("Content-Type", "application/json")
	if status != 403 {
		r.Header.Set("X-Lifeline-Request", "1")
	}
	res, err := c.client.Do(r)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != status {
		c.t.Fatalf("%s %s: expected %d, got %d %s (%v)", method, path, status, res.StatusCode, data, err)
	}
	if status == 201 {
		var item struct{ ID string }
		if json.Unmarshal(data, &item) != nil || item.ID == "" || res.Header.Get("Location") != path+"/"+item.ID {
			c.t.Fatalf("invalid creation response: %s", data)
		}
		return res.Header.Get("Location")
	}
	return string(data)
}

func connect(t *testing.T, m *config.Manager) managementClient {
	t.Helper()
	return connectWithKeys(t, m, nil)
}

func connectWithKeys(t *testing.T, m *config.Manager, keys *keystore.Keys) managementClient {
	t.Helper()
	key := auth.NewKey()
	srv := httptest.NewServer(api.NewManagementServerWithKeys(key, m, keys).Handler)
	t.Cleanup(srv.Close)
	c := managementClient{t, srv.Client(), srv.URL}
	c.call("GET", settingsPath, "", 401)
	c.call("POST", poolsPath, "{}", 401)
	c.call("GET", poolsPath+"/example/servers", "", 401)
	link, err := cli.DashboardURL(srv.URL, key)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	c.client.Jar, err = cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	c.call("POST", "/api/v1/auth/login", `{"token":"`+u.Fragment+`"}`, 204)
	return c
}

func TestManagementPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "api.db")
	open := func() (*sqlite.Store, *config.Manager) {
		db, err := sqlite.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		m := config.NewManager(db)
		if err := m.Load(t.Context()); err != nil {
			t.Fatal(err)
		}
		return db, m
	}
	db, m := open()
	defer db.Close()
	c := connect(t, m)
	c.call("PATCH", settingsPath, `{"log_level":"debug"}`, 403)
	c.call("DELETE", settingsPath, "", 405)
	c.call("PATCH", settingsPath, `{"default_connect_timeout":"2s","default_max_connections":13,"metrics_enabled":false}`, 200)
	if c.call("GET", poolsPath, "", 200) != "[]" {
		t.Fatal("expected empty list")
	}
	pool := c.call("POST", poolsPath, `{"name":"Web","protocol":"http"}`, 201)
	other := c.call("POST", poolsPath, `{"name":"TCP","protocol":"tcp"}`, 201)
	c.call("PATCH", pool, `{"is_enabled":false,"algorithm":"least_connections"}`, 200)
	item := c.call("POST", pool+"/servers", `{"name":"one","address":"::1","port":8080}`, 201)
	c.call("PATCH", item, `{"is_backup":true,"max_connections":0}`, 200)
	c.call("GET", other+strings.TrimPrefix(item, pool), "", 404)
	c.call("PATCH", settingsPath, `{"default_max_connections":100}`, 200)
	for _, bad := range []string{`{"default_idle_timeout":0}`, `{"log_level":"bogus"}`, `{"default_tls_policy_id":"missing"}`, `{"metrics_enabled":null}`} {
		c.call("PATCH", settingsPath, bad, 422)
	}
	for _, bad := range []string{`{"id":"override"}`, `{"servers":[]}`, `{"algorithm":"bogus"}`, `{"rate_limit_policy_id":"missing"}`} {
		c.call("PATCH", pool, bad, 422)
	}
	for _, bad := range []string{`{"pool_id":"other"}`, `{"port":65536}`, `{"weight":0}`, `{"address":"host:80"}`} {
		c.call("PATCH", item, bad, 422)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, manager := open()
	defer reopened.Close()
	c = connect(t, manager)
	for path, want := range map[string][]string{
		settingsPath:      {`"metrics_enabled":false`, `"default_max_connections":100`, `"default_tls_policy_id":null`},
		pool:              {`"is_enabled":false`, `"connect_timeout":"2s"`, `"max_connections":13`, `"algorithm":"least_connections"`},
		item:              {`"is_backup":true`, `"weight":1`, `"port":8080`, `"address":"::1"`, `"max_connections":0`},
		pool + "/servers": {`"name":"one"`},
	} {
		got := c.call("GET", path, "", 200)
		for _, part := range want {
			if !strings.Contains(got, part) {
				t.Fatalf("%s missing %s", got, part)
			}
		}
	}
	c.call("DELETE", item, "", 204)
	c.call("GET", item, "", 404)
	c.call("DELETE", pool, "", 204)
	c.call("GET", pool, "", 404)
	if err := manager.Update(t.Context(), func(s *config.Snapshot) error {
		l := s.Settings.NewListener(domain.TLSDisabled)
		l.ID, l.Name, l.Protocol, l.Port, l.DefaultPoolID = "listener", "test", domain.ProtocolTCP, 8080, s.Pools[0].ID
		s.Listeners = append(s.Listeners, l)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	c.call("DELETE", other, "", 409)
	c.call("GET", other, "", 200)
}
