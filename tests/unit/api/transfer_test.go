package api_test

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"path"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/guhansattanathan/LifelineLB/internal/cli"
	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/control/store/sqlite"
)

const exportPath = "/api/v1/config/export"
const importPath = "/api/v1/config/import"
const auditPath = "/api/v1/audit-logs"

func TestConfigurationTransfer(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "config.db")
	db, err := sqlite.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	m := config.NewManager(db)
	if err := m.Load(t.Context()); err != nil {
		t.Fatal(err)
	}
	keys, err := cli.TLSKeys(filepath.Join(dir, "tls.master"), true)
	if err != nil {
		t.Fatal(err)
	}
	c := connectWithKeys(t, m, keys)
	empty := c.call("GET", exportPath, "", 200)
	c.call("POST", importPath, empty, 403)
	c.call("PATCH", settingsPath, `{"instance_name":"not-for-audit"}`, 200)
	pool := c.call("POST", poolsPath, `{"name":"primary","protocol":"http"}`, 201)
	member := c.call("POST", pool+"/servers", `{"name":"one","address":"api.internal","port":8080}`, 201)
	route := c.call("POST", "/api/v1/routing-policies", `{"name":"routes"}`, 201)
	c.call("POST", route+"/rules", fmt.Sprintf(`{"name":"rule","path":"/","target_pool_id":%q}`, path.Base(pool)), 201)
	c.call("POST", "/api/v1/rate-limit-policies", `{"name":"rate"}`, 201)
	c.call("POST", "/api/v1/affinity-policies", `{"name":"sticky"}`, 201)
	c.call("POST", "/api/v1/health-check-policies", `{"name":"probe","protocol":"tcp"}`, 201)
	c.call("POST", "/api/v1/listeners", fmt.Sprintf(`{"name":"web","port":8080,"protocol":"http","default_pool_id":%q,"routing_policy_id":%q}`, path.Base(pool), path.Base(route)), 201)
	portable := c.call("GET", exportPath, "", 200)
	c.call("POST", importPath, empty, 200)
	c.call("GET", member, "", 404)
	c.call("POST", importPath, portable, 200)
	c.call("GET", member, "", 200)
	chain, secret := identityPEM(t, 11, false)
	cert := c.call("POST", "/api/v1/certificates", fmt.Sprintf(`{"name":"web","certificate_pem":%q,"private_key_pem":%q}`, chain, secret), 201)
	c.call("POST", "/api/v1/tls-policies", fmt.Sprintf(`{"name":"edge","certificate_ids":[%q]}`, path.Base(cert)), 201)
	document := c.call("GET", exportPath, "", 200)
	t.Run("destination identity", func(t *testing.T) {
		destDir := t.TempDir()
		destDB, err := sqlite.Open(filepath.Join(destDir, "destination.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer destDB.Close()
		dest := config.NewManager(destDB)
		if err := dest.Load(t.Context()); err != nil {
			t.Fatal(err)
		}
		destKeys, err := cli.TLSKeys(filepath.Join(destDir, "tls.master"), true)
		if err != nil {
			t.Fatal(err)
		}
		d := connectWithKeys(t, dest, destKeys)
		d.call("POST", importPath, document, 422)
		identity := fmt.Sprintf(`{"name":"local","certificate_pem":%q,"private_key_pem":%q}`, chain, secret)
		local := d.call("POST", "/api/v1/certificates", identity, 201)
		d.call("POST", importPath, document, 200)
		s, err := destDB.Load(t.Context())
		if err != nil || len(s.Certificates) != 1 || len(s.TLSPolicies) != 1 || len(s.TLSPolicies[0].CertificateIDs) != 1 || s.TLSPolicies[0].CertificateIDs[0] != path.Base(local) {
			t.Fatal("destination key binding was lost", err)
		}
		if _, err := destKeys.Identity(&s.Certificates[0]); err != nil {
			t.Fatal(err)
		}
		d.call("POST", "/api/v1/certificates", identity, 201)
		d.call("POST", importPath, document, 422)
	})
	for _, s := range []string{"PRIVATE KEY", "private_key", "sealed_key", "local:", "audit_log", strings.Split(secret, "\n")[1]} {
		if strings.Contains(document, s) {
			t.Fatal("sensitive field in export")
		}
	}
	c.call("PATCH", settingsPath, `{"instance_name":"changed"}`, 200)
	c.call("POST", importPath, document, 200)
	if err := m.Load(t.Context()); err != nil {
		t.Fatal(err)
	}
	before, err := m.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if before.Settings.InstanceName != "not-for-audit" || len(before.Certificates) != 1 {
		t.Fatal("restore failed")
	}
	if _, err := keys.Identity(&before.Certificates[0]); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		`{"version":1}`,
		strings.Replace(document, `"version":1`, `"version":99`, 1),
		strings.Replace(document, `"address":"api.internal"`, `"address":"host:80"`, 1),
		strings.Replace(document, `"target_pool_id":"`, `"target_pool_id":"missing-`, 1),
		strings.Replace(document, `"certificate_pem":`, `"private_key_ref":"attack","certificate_pem":`, 1),
	} {
		if bad == document {
			t.Fatal("test substitution failed")
		}
		c.call("POST", importPath, bad, 422)
	}
	after, err := db.Load(t.Context())
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("rejected import changed database", err)
	}
	active, err := m.Snapshot()
	if err != nil || !reflect.DeepEqual(before, active) {
		t.Fatal("rejected import changed active snapshot", err)
	}
	c.call("GET", auditPath+"?limit=201", "", 400)
	history := c.call("GET", auditPath+"?limit=200", "", 200)
	if strings.Contains(history, "not-for-audit") || strings.Contains(history, "PRIVATE KEY") || strings.Contains(history, "certificate_pem") {
		t.Fatal("request content in audit log")
	}
	var events []config.AuditEvent
	if err := json.Unmarshal([]byte(history), &events); err != nil {
		t.Fatal(err)
	}
	successes, failures := 0, 0
	foundCreate := false
	for i, e := range events {
		if e.At.IsZero() || (i > 0 && events[i-1].ID <= e.ID) {
			t.Fatal("invalid audit order")
		}
		if e.Route == importPath && e.Status == 200 {
			successes++
		}
		if e.Route == importPath && e.Status == 422 {
			failures++
		}
		if e.ResourceID == path.Base(pool) && e.Status == 201 && e.Actor == "owner" {
			foundCreate = true
		}
	}
	if successes != 3 || failures != 5 || !foundCreate {
		t.Fatalf("audit events missing: %d %d %v", successes, failures, foundCreate)
	}
	page := c.call("GET", fmt.Sprintf("%s?limit=1&before_id=%d", auditPath, events[0].ID), "", 200)
	var older []config.AuditEvent
	if json.Unmarshal([]byte(page), &older) != nil || len(older) != 1 || older[0].ID != events[1].ID {
		t.Fatal("bad audit page")
	}
	c.client.Jar = nil
	for _, p := range []string{auditPath, exportPath} {
		c.call("GET", p, "", 401)
	}
	c.call("POST", importPath, empty, 401)
}

func TestAuditFailureRollsBackUpdate(t *testing.T) {
	file := filepath.Join(t.TempDir(), "audit.db")
	db, err := sqlite.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	manager := config.NewManager(db)
	if err := manager.Load(t.Context()); err != nil {
		t.Fatal(err)
	}
	c := connect(t, manager)
	raw, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	if _, err := raw.Exec(`CREATE TRIGGER fail_audit BEFORE INSERT ON audit_log WHEN NEW.status=200 BEGIN SELECT RAISE(ABORT,'test failure'); END`); err != nil {
		t.Fatal(err)
	}
	c.call("PATCH", settingsPath, `{"instance_name":"must roll back"}`, 500)
	for _, read := range []func() (config.Snapshot, error){manager.Snapshot, func() (config.Snapshot, error) { return db.Load(t.Context()) }} {
		s, err := read()
		if err != nil || s.Settings.InstanceName == "must roll back" {
			t.Fatal("unaudited change committed", err)
		}
	}
}
