// Package sqlite persists a single Lifeline instance's configuration.
package sqlite

import (
	"context"
	"database/sql"
	"database/sql/driver"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
	_ "modernc.org/sqlite"
)

//go:embed migrations/001.sql
var schema string

//go:embed migrations/002.sql
var optionalProbePort string

//go:embed migrations/003.sql
var sealedCertificateKeys string

//go:embed migrations/004.sql
var auditSchema string

type Store struct{ db *sql.DB }

// Open initializes a new file or opens a supported database.
func Open(path string) (*Store, error) {
	if path == "" || strings.Contains(path, "?") {
		return nil, fmt.Errorf("expected a SQLite file path")
	}
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db}
	err = s.transaction(context.Background(), func(tx *sql.Tx) error {
		var version int
		if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
			return err
		}
		switch version {
		case 4:
			return nil
		case 0:
			if _, err := tx.Exec(schema); err != nil {
				return err
			}
			settings := domain.NewGlobalSettings()
			if err := globalSettingsRows.insert(tx, []domain.GlobalSettings{settings}); err != nil {
				return err
			}
			fallthrough
		case 1:
			if _, err := tx.Exec(optionalProbePort); err != nil {
				return fmt.Errorf("migrate health check ports: %w", err)
			}
			fallthrough
		case 2:
			if _, err := tx.Exec(sealedCertificateKeys); err != nil {
				return fmt.Errorf("migrate certificate keys: %w", err)
			}
			fallthrough
		case 3:
			if _, err := tx.Exec(auditSchema); err != nil {
				return fmt.Errorf("migrate audit log: %w", err)
			}
			_, err := tx.Exec("PRAGMA user_version=4")
			return err
		default:
			return fmt.Errorf("unsupported schema version %d", version)
		}
	})
	if err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}
func (s *Store) Close() error { return s.db.Close() }
func (s *Store) transaction(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// Table definitions are private constants. Only bound parameters carry user data.
type table[T any] struct {
	name, columns, order string
	fields               func(*T) []any
}

func (t table[T]) insert(tx *sql.Tx, items []T) error {
	if len(items) == 0 {
		return nil
	}
	marks := "?" + strings.Repeat(",?", strings.Count(t.columns, ","))
	stmt, err := tx.Prepare("INSERT INTO " + t.name + " (" + t.columns + ") VALUES (" + marks + ")")
	if err != nil {
		return err
	}
	defer stmt.Close()
	for i := range items {
		if _, err := stmt.Exec(t.fields(&items[i])...); err != nil {
			return fmt.Errorf("%s row %d: %w", t.name, i, err)
		}
	}
	return nil
}

func (t table[T]) read(tx *sql.Tx, out *[]T) error {
	rows, err := tx.Query("SELECT " + t.columns + " FROM " + t.name + " ORDER BY " + t.order)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var item T
		if err := rows.Scan(t.fields(&item)...); err != nil {
			return fmt.Errorf("%s: %w", t.name, err)
		}
		*out = append(*out, item)
	}
	return rows.Err()
}

type jsonColumn[T any] struct{ dest *T }

func jsonField[T any](dest *T) jsonColumn[T] { return jsonColumn[T]{dest} }
func (c jsonColumn[T]) Value() (driver.Value, error) {
	b, err := json.Marshal(c.dest)
	return string(b), err
}
func (c jsonColumn[T]) Scan(value any) error {
	s, ok := value.(string)
	if !ok {
		return fmt.Errorf("expected JSON text, got %T", value)
	}
	return json.Unmarshal([]byte(s), c.dest)
}
