package config

import (
	"context"
	"errors"
	"time"
)

// AuditEvent holds allowlisted metadata only. Route is a template, never a URL.
type AuditEvent struct {
	ID         int64     `json:"id"`
	At         time.Time `json:"at"`
	Actor      string    `json:"actor"`
	Method     string    `json:"method"`
	Route      string    `json:"route"`
	ResourceID string    `json:"resource_id,omitempty"`
	Status     int       `json:"status"`
}

type AuditStore interface {
	UpdateAudited(context.Context, *AuditEvent, func(*Snapshot) error) error
	RecordAudit(context.Context, AuditEvent) error
	AuditLog(ctx context.Context, before int64, limit int) ([]AuditEvent, error)
}

var ErrAuditUnavailable = errors.New("audit storage unavailable")

func (m *Manager) RecordAudit(ctx context.Context, e AuditEvent) error {
	store, ok := m.store.(AuditStore)
	if !ok {
		return ErrAuditUnavailable
	}
	return store.RecordAudit(ctx, e)
}

func (m *Manager) AuditLog(ctx context.Context, before int64, limit int) ([]AuditEvent, error) {
	store, ok := m.store.(AuditStore)
	if !ok {
		return nil, ErrAuditUnavailable
	}
	return store.AuditLog(ctx, before, limit)
}
