package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
)

var _ config.AuditStore = (*Store)(nil)

func insertAudit(tx *sql.Tx, e config.AuditEvent) error {
	_, err := tx.Exec("INSERT INTO audit_log (occurred_at,actor,method,route,resource_id,status) VALUES (?,?,?,?,?,?)", time.Now().UTC(), e.Actor, e.Method, e.Route, e.ResourceID, e.Status)
	return err
}

func (s *Store) RecordAudit(ctx context.Context, e config.AuditEvent) error {
	return s.transaction(ctx, func(tx *sql.Tx) error { return insertAudit(tx, e) })
}

func (s *Store) AuditLog(ctx context.Context, before int64, limit int) ([]config.AuditEvent, error) {
	query := "SELECT id,occurred_at,actor,method,route,resource_id,status FROM audit_log"
	var args []any
	if before > 0 {
		query += " WHERE id < ?"
		args = append(args, before)
	}
	rows, err := s.db.QueryContext(ctx, query+" ORDER BY id DESC LIMIT ?", append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []config.AuditEvent{}
	for rows.Next() {
		var e config.AuditEvent
		if err := rows.Scan(&e.ID, &e.At, &e.Actor, &e.Method, &e.Route, &e.ResourceID, &e.Status); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
