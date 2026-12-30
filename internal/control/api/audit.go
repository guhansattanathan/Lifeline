package api

import (
	"context"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/guhansattanathan/LifelineLB/internal/control/auth"
	"github.com/guhansattanathan/LifelineLB/internal/control/config"
)

const auditPath = "/api/v1/audit-logs"

type auditMode int

const (
	auditAuth auditMode = iota
	auditManagement
	auditPolling
)

type auditWriter struct {
	http.ResponseWriter
	status int
}

func (w *auditWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

// Failed requests and non-mutating operations have no configuration transaction.
// Record them independently without retaining request bodies, cookies or URLs.
func audited(manager *config.Manager, sessions *auth.Manager, route string, mode auditMode, next http.Handler) http.Handler {
	if manager == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor := "anonymous"
		if sessions.Valid(sessionID(r)) {
			actor = "owner"
		}
		aw := &auditWriter{ResponseWriter: w}
		next.ServeHTTP(aw, r)
		status := aw.status
		if status == 0 {
			status = 200
		}
		if status < 400 {
			if mode == auditManagement && r.Method != "GET" && r.Method != "HEAD" {
				return
			}
			if route == auditPath || mode == auditPolling {
				return
			}
			if route == "/api/v1/auth/login" || route == "/api/v1/auth/cli" {
				actor = "owner"
			}
		}
		method := r.Method
		switch method {
		case "GET", "HEAD", "POST", "PATCH", "DELETE":
		default:
			method = "OTHER"
		}
		event := config.AuditEvent{Actor: actor, Route: route, Method: method, Status: status, ResourceID: resourceID(r)}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Second)
		defer cancel()
		if err := manager.RecordAudit(ctx, event); err != nil {
			log.Print("could not record management audit event")
		}
	})
}

func resourceID(r *http.Request) string {
	for _, name := range []string{"id", "server", "rule", "pool", "policy"} {
		if value := r.PathValue(name); value != "" {
			if id, err := uuid.Parse(value); err == nil {
				return id.String()
			}
			return ""
		}
	}
	return ""
}

func auditLog(w http.ResponseWriter, r *http.Request, m *config.Manager) {
	q := r.URL.Query()
	limit := 50
	var before int64
	var err error
	if q.Has("limit") {
		limit, err = strconv.Atoi(q.Get("limit"))
	}
	if err != nil || limit < 1 || limit > 200 {
		writeError(w, 400, "invalid_limit", "Limit must be between 1 and 200.")
		return
	}
	if q.Has("before_id") {
		before, err = strconv.ParseInt(q.Get("before_id"), 10, 64)
		if err != nil || before <= 0 {
			writeError(w, 400, "invalid_cursor", "Expected a positive before_id.")
			return
		}
	}
	events, err := m.AuditLog(r.Context(), before, limit)
	if err != nil {
		writeError(w, 500, "internal_error", "Audit log unavailable.")
		return
	}
	WriteJSON(w, 200, events)
}
