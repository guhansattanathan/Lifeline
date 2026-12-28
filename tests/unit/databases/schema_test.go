package databases_test

import (
	"database/sql"
	"errors"
	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"path/filepath"
	"testing"

	"github.com/guhansattanathan/LifelineLB/internal/control/store/sqlite"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
	driver "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// Initialize through the real migration, then exercise constraints directly
// so application validation cannot mask a missing database constraint.
func schemaDB(t *testing.T, seed func(*config.Snapshot) error) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "schema.db")
	store, err := sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if seed != nil {
		err = store.Update(t.Context(), seed)
	}
	if closeErr := store.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func requireConstraint(t *testing.T, err error, code int) {
	t.Helper()
	var e *driver.Error
	if !errors.As(err, &e) || e.Code() != code {
		t.Fatalf("expected SQLite constraint code %d, got %v", code, err)
	}
}

func TestGlobalSettingsSingleton(t *testing.T) {
	db := schemaDB(t, nil)
	var count, id int
	if err := db.QueryRow("SELECT count(*), min(id) FROM global_settings").Scan(&count, &id); err != nil {
		t.Fatal(err)
	}
	if count != 1 || id != 1 {
		t.Fatalf("expected one settings row with ID 1, got count=%d id=%d", count, id)
	}
	_, err := db.Exec("UPDATE global_settings SET id = 2")
	requireConstraint(t, err, sqlite3.SQLITE_CONSTRAINT_CHECK)
	_, err = db.Exec("INSERT INTO global_settings SELECT * FROM global_settings")
	requireConstraint(t, err, sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY)
}

func TestCertificatePositionsAreUniqueWithinRole(t *testing.T) {
	db := schemaDB(t, func(c *config.Snapshot) error {
		policy := domain.NewTLSPolicy()
		policy.ID, policy.Name = "web", "Web"
		policy.CertificateIDs = []string{"a"}
		c.TLSPolicies = []domain.TLSPolicy{policy}
		c.Certificates = []domain.Certificate{{ID: "a"}, {ID: "b"}}
		return nil
	})
	const insert = `INSERT INTO tls_policy_certificates
        (tls_policy_id, certificate_id, role, position) VALUES ('web', 'b', ?, ?)`
	_, err := db.Exec(insert, "identity", 0)
	requireConstraint(t, err, sqlite3.SQLITE_CONSTRAINT_UNIQUE)
	if _, err := db.Exec(insert, "identity", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(insert, "trust", 0); err != nil {
		t.Fatal(err)
	}
}
