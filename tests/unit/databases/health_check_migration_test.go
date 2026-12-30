package databases_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/guhansattanathan/LifelineLB/internal/control/store/sqlite"
)

func TestOptionalProbePortMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "upgrade.db")
	schema, err := os.ReadFile("../../../internal/control/store/sqlite/migrations/001.sql")
	if err != nil {
		t.Fatal(err)
	}
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	if _, err := old.Exec(string(schema) + `
 PRAGMA user_version=1;
 INSERT INTO health_check_policies VALUES
 ('check','test','','tcp',0,NULL,5000000000,2000000000,2,3,'','','[]','443',1,1,1,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
 `); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	upgraded, err := sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := upgraded.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var port int
	var kind string
	if err := db.QueryRow("SELECT port,typeof(port) FROM health_check_policies WHERE id='check'").Scan(&port, &kind); err != nil || port != 443 || kind != "integer" {
		t.Fatalf("migrated port %d (%s), error %v", port, kind, err)
	}
	for _, value := range []any{8080, 65535, nil} {
		if _, err := db.Exec("UPDATE health_check_policies SET port=?", value); err != nil {
			t.Fatal(err)
		}
	}
	for _, value := range []int{0, 65536} {
		if _, err := db.Exec("UPDATE health_check_policies SET port=?", value); err == nil {
			t.Fatalf("accepted invalid port %d", value)
		}
	}
}
