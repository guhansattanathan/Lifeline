package api_test

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/control/store/sqlite"
)

func TestListenersAndPolicies(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "phase4.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	m := config.NewManager(db)
	if err := m.Load(t.Context()); err != nil {
		t.Fatal(err)
	}
	c := connect(t, m)
	const (
		listeners = "/api/v1/listeners"
		checks    = "/api/v1/health-check-policies"
		limits    = "/api/v1/rate-limit-policies"
		affinity  = "/api/v1/affinity-policies"
		routes    = "/api/v1/routing-policies"
	)
	for _, endpoint := range []string{listeners, checks, limits, affinity, routes} {
		if c.call("GET", endpoint, "", 200) != "[]" {
			t.Fatal("expected empty collection", endpoint)
		}
		c.call("POST", endpoint, "{}", 403)
		c.call("POST", endpoint, `{"id":"forged"}`, 422)
		c.call("PATCH", endpoint+"/missing", `{"name":"new"}`, 404)
	}
	check := c.call("POST", checks, `{"name":"probe","protocol":"http"}`, 201)
	c.call("PATCH", check, `{"port":8080,"timeout":"500ms"}`, 200)
	c.call("PATCH", check, `{"port":null}`, 200)
	c.call("PATCH", check, `{"expected_status_codes":[700]}`, 422)
	limit := c.call("POST", limits, `{"name":"requests"}`, 201)
	c.call("PATCH", limit, `{"scope":"per_header","header_name":"X-Client"}`, 200)
	c.call("PATCH", limit, `{"limit":0}`, 422)
	sticky := c.call("POST", affinity, `{"name":"sticky","type":"cookie"}`, 201)
	c.call("PATCH", sticky, `{"ttl":"10m"}`, 200)
	c.call("PATCH", sticky, `{"cookie_name":"bad name"}`, 422)
	httpPool := c.call("POST", poolsPath, fmt.Sprintf(`{"name":"Web","protocol":"http","health_check_policy_id":%q,"affinity_policy_id":%q}`, path.Base(check), path.Base(sticky)), 201)
	tcpPool := c.call("POST", poolsPath, `{"name":"Data","protocol":"tcp"}`, 201)
	c.call("PATCH", tcpPool, fmt.Sprintf(`{"affinity_policy_id":%q}`, path.Base(sticky)), 422)
	policy := c.call("POST", routes, `{"name":"Web"}`, 201)
	c.call("PATCH", policy, `{"description":"Reusable"}`, 200)
	rules := policy + "/rules"
	makeRule := func(priority int, pool string) string {
		return fmt.Sprintf(`{"name":"path","priority":%d,"path":"/orders","headers":{"X-A":"one"},"target_pool_id":%q}`, priority, path.Base(pool))
	}
	rule := c.call("POST", rules, makeRule(20, httpPool), 201)
	c.call("POST", rules, makeRule(20, httpPool), 422)
	c.call("POST", rules, makeRule(10, tcpPool), 422)
	first := c.call("POST", rules, makeRule(10, httpPool), 201)
	c.call("PATCH", rule, `{"headers":{"X-B":"two"}}`, 200)
	other := c.call("POST", routes, `{"name":"other"}`, 201)
	c.call("GET", other+"/rules/"+path.Base(rule), "", 404)
	list := c.call("GET", rules, "", 200)
	if !strings.HasPrefix(list, "[") || strings.Index(list, path.Base(first)) >= strings.Index(list, path.Base(rule)) {
		t.Fatal("rule ordering", list)
	}
	c.call("PATCH", settingsPath, `{"default_idle_timeout":"40s"}`, 200)
	body := fmt.Sprintf(`{"name":"web","port":8080,"protocol":"http","default_pool_id":%q,"routing_policy_id":%q,"rate_limit_policy_id":%q}`, path.Base(httpPool), path.Base(policy), path.Base(limit))
	listener := c.call("POST", listeners, body, 201)
	c.call("POST", listeners, body, 409)
	c.call("PATCH", listener, `{"mode":"L4"}`, 422)
	c.call("PATCH", listener, `{"tls_mode":"passthrough"}`, 422)
	c.call("PATCH", listener, `{"is_enabled":false}`, 200)
	tcp := c.call("POST", listeners, fmt.Sprintf(`{"name":"data","port":8080,"protocol":"tcp","tls_mode":"passthrough","default_pool_id":%q}`, path.Base(tcpPool)), 201)
	c.call("PATCH", tcp, fmt.Sprintf(`{"routing_policy_id":%q}`, path.Base(policy)), 422)
	c.call("PATCH", listener, `{"is_enabled":true}`, 409)
	for _, item := range []string{check, limit, sticky, policy, httpPool} {
		c.call("DELETE", item, "", 409)
	}
	if err := m.Load(t.Context()); err != nil {
		t.Fatal(err)
	}
	for item, want := range map[string][]string{
		listener: {`"mode":"L7"`, `"idle_timeout":"40s"`, `"is_enabled":false`},
		tcp:      {`"mode":"L4"`},
		check:    {`"port":null`, `"timeout":"500ms"`, `"expected_status_codes":[200]`},
		sticky:   {`"ttl":"10m0s"`}, limit: {`"header_name":"X-Client"`},
		policy: {`"description":"Reusable"`}, rule: {`"headers":{"X-B":"two"}`},
	} {
		got := c.call("GET", item, "", 200)
		for _, part := range want {
			if !strings.Contains(got, part) {
				t.Fatalf("%s missing %s", got, part)
			}
		}
	}
	for _, item := range []string{listener, tcp, rule, policy, other, httpPool, tcpPool, check, limit, sticky} {
		c.call("DELETE", item, "", 204)
		c.call("GET", item, "", 404)
	}
	c.client.Jar = nil
	c.call("GET", listeners, "", 401)
	c.call("POST", limits, `{"name":"unauthorized"}`, 401)
}
