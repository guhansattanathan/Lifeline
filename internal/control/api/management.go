package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/auth"
	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/control/keystore"
)

const poolsPath = "/api/v1/backend-pools"

type patch map[string]json.RawMessage
type fields map[string]any
type operation func(*config.Snapshot, *http.Request, patch) (any, error)

var errMissing = errors.New("resource not found")

type fieldError struct{ message string }

func (e *fieldError) Error() string { return e.message }

func invalidField(format string, args ...any) error {
	return &fieldError{fmt.Sprintf(format, args...)}
}

// Writable fields point into the transaction snapshot. Omitted values keep
// their existing values or creation defaults. Only optional fields may clear.
func (f fields) apply(input patch) error {
	for name, raw := range input {
		dst, ok := f[name]
		if !ok {
			return invalidField("unknown or read-only field %q", name)
		}
		if string(raw) == "null" {
			switch dst.(type) {
			case **string, **uint16:
			default:
				return invalidField("%s cannot be null", name)
			}
		}
		if d, ok := dst.(*time.Duration); ok {
			var value string
			if json.Unmarshal(raw, &value) != nil {
				return invalidField("%s requires a duration string", name)
			}
			parsed, err := time.ParseDuration(value)
			if err != nil || parsed <= 0 {
				return invalidField("%s requires a positive duration", name)
			}
			*d = parsed
		} else if err := json.Unmarshal(raw, dst); err != nil {
			return invalidField("invalid value for %s", name)
		}
	}
	return nil
}

func (f fields) view() fields {
	for name, v := range f {
		if d, ok := v.(*time.Duration); ok {
			f[name] = d.String()
		}
	}
	return f
}

func registerManagement(mux *http.ServeMux, sessions *auth.Manager, manager *config.Manager, keys *keystore.Keys) {
	route := func(path, allow string, op operation) {
		methods := strings.Split(allow, ", ")
		handler := localOnly(requireSession(sessions, func(w http.ResponseWriter, r *http.Request) {
			if !slices.Contains(methods, r.Method) {
				w.Header().Set("Allow", allow)
				writeError(w, 405, "method_not_allowed", "Method not allowed.")
				return
			}
			if path == auditPath {
				auditLog(w, r, manager)
				return
			}
			serveOperation(w, r, manager, path, op)
		}))
		mux.Handle(path, audited(manager, sessions, path, auditManagement, handler))
	}
	route(auditPath, "GET, HEAD", nil)
	route(exportPath, "GET, HEAD", exportConfiguration)
	route(importPath, "POST", importConfiguration)
	route("/api/v1/settings", "GET, HEAD, PATCH", settings)
	route(poolsPath, "GET, HEAD, POST", pools)
	route(poolsPath+"/{pool}", "GET, HEAD, PATCH, DELETE", pool)
	route(poolsPath+"/{pool}/servers", "GET, HEAD, POST", servers)
	route(poolsPath+"/{pool}/servers/{server}", "GET, HEAD, PATCH, DELETE", server)
	registerListenersAndPolicies(route)
	registerTLS(route, keys)
}

func serveOperation(w http.ResponseWriter, r *http.Request, manager *config.Manager, path string, op operation) {
	var result any
	var err error
	read := r.Method == "GET" || r.Method == "HEAD"
	if read {
		var snapshot config.Snapshot
		snapshot, err = manager.Snapshot()
		if err == nil {
			result, err = op(&snapshot, r, nil)
		}
	} else {
		if r.Header.Get("X-Lifeline-Request") != "1" {
			writeError(w, 403, "forbidden", "Missing request header.")
			return
		}
		var input patch
		if r.Method != "DELETE" {
			limit := int64(maxBodyBytes)
			if path == importPath {
				limit = 16 << 20
			}
			if !readLimitedJSON(w, r, &input, limit) {
				return
			}
			if len(input) == 0 {
				writeError(w, 400, "invalid_request", "Provide at least one field.")
				return
			}
		}
		event := config.AuditEvent{Actor: "owner", Method: r.Method, Route: path, ResourceID: resourceID(r), Status: 200}
		if r.Method == "POST" && path != importPath {
			event.Status = 201
		}
		if r.Method == "DELETE" {
			event.Status = 204
		}
		err = manager.UpdateAudited(r.Context(), &event, func(s *config.Snapshot) error {
			var editErr error
			result, editErr = op(s, r, input)
			if resource, ok := result.(fields); ok {
				if id, ok := resource["id"].(string); ok {
					event.ResourceID = id
				}
			}
			return editErr
		})
	}
	if err != nil {
		var invalid *fieldError
		switch {
		case errors.Is(err, errMissing):
			writeError(w, 404, "not_found", "Resource not found.")
		case errors.As(err, &invalid):
			writeError(w, 422, "invalid_field", invalid.Error())
		case errors.Is(err, config.ErrBindingConflict):
			writeError(w, 409, "binding_conflict", "Another enabled listener already uses this address and port.")
		case errors.Is(err, config.ErrInvalidConfiguration):
			if r.Method == "DELETE" {
				writeError(w, 409, "in_use", "The resource is still referenced.")
			} else {
				writeError(w, 422, "invalid_configuration", "Check settings, protocols and policy references.")
			}
		case errors.Is(err, config.ErrNotLoaded):
			writeError(w, 503, "unavailable", "Configuration is unavailable.")
		default:
			writeError(w, 500, "internal_error", "Configuration operation failed.")
		}
		return
	}
	if path == exportPath {
		w.Header().Set("Content-Disposition", `attachment; filename="lifeline-config.json"`)
	}
	if path == importPath {
		WriteJSON(w, 200, result)
		return
	}
	switch r.Method {
	case "DELETE":
		w.WriteHeader(204)
	case "POST":
		if resource, ok := result.(fields); ok {
			if id, ok := resource["id"].(string); ok {
				w.Header().Set("Location", r.URL.EscapedPath()+"/"+id)
			}
		}
		WriteJSON(w, 201, result)
	default:
		WriteJSON(w, 200, result)
	}

}
