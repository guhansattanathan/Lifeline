package api

import (
	"crypto/rand"
	_ "embed"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/auth"
	"github.com/guhansattanathan/LifelineLB/internal/control/config"
)

//go:embed dashboard.html
var dashboard []byte

const cookieName = "lifeline_session"

func sessionID(r *http.Request) string {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

func setSession(w http.ResponseWriter, id string) {
	c := &http.Cookie{Name: cookieName, Value: id, Path: "/api/v1/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: int(auth.SessionTTL / time.Second)}
	if id == "" {
		c.MaxAge = -1
	}
	http.SetCookie(w, c)
}

func requireSession(m *auth.Manager, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !m.Valid(sessionID(r)) {
			writeError(w, 401, "unauthorized", "Run lifeline dashboard to sign in.")
			return
		}
		next(w, r)
	}
}

// Only the CLI and same-origin browser requests may use local management routes.
func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		addr, _ := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
		host, _, err := net.SplitHostPort(r.Host)
		origin := r.Header.Get("Origin")
		site := r.Header.Get("Sec-Fetch-Site")
		if err != nil || host != "127.0.0.1" || (addr != nil && addr.String() != r.Host) ||
			(origin != "" && origin != "http://"+r.Host) ||
			(site != "" && site != "same-origin" && site != "none" && r.Method != "GET" && r.Method != "HEAD") {
			writeError(w, 403, "forbidden", "Local requests only.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func registerAuth(mux *http.ServeMux, m *auth.Manager, manager *config.Manager) {
	route := func(method, path string, fn http.HandlerFunc) {
		handler := localOnly(fn)
		if method == "POST" {
			handler = audited(manager, m, path, auditAuth, handler)
		}
		mux.Handle(method+" "+path, handler)
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			allow := method
			if method == "GET" {
				allow = "GET, HEAD"
			}
			w.Header().Set("Allow", allow)
			writeError(w, 405, "method_not_allowed", "Method not allowed.")
		})
	}
	route("GET", "/dashboard", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Referrer-Policy", "no-referrer")
		n := rand.Text()
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'nonce-"+n+"'; style-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		_, _ = w.Write([]byte(strings.ReplaceAll(string(dashboard), "__NONCE__", n)))
	})
	route("POST", "/api/v1/auth/cli", func(w http.ResponseWriter, r *http.Request) {
		var req auth.Request
		if !ReadJSON(w, r, &req) {
			return
		}
		c, ok := m.Issue(req)
		if !ok {
			writeError(w, 401, "unauthorized", "CLI authentication failed.")
			return
		}
		WriteJSON(w, 200, c)
	})
	route("POST", "/api/v1/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Token string }
		if !ReadJSON(w, r, &body) {
			return
		}
		id, ok := m.Exchange(body.Token, sessionID(r))
		if !ok {
			writeError(w, 401, "invalid_token", "Invalid or expired login link.")
			return
		}
		setSession(w, id)
		w.WriteHeader(204)
	})
	route("GET", "/api/v1/auth/session", requireSession(m, func(w http.ResponseWriter, r *http.Request) {
		WriteJSON(w, 200, map[string]bool{"authenticated": true})
	}))
	route("POST", "/api/v1/auth/logout", requireSession(m, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Lifeline-Request") != "1" {
			writeError(w, 403, "forbidden", "Missing request header.")
			return
		}
		m.Revoke(sessionID(r))
		setSession(w, "")
		w.WriteHeader(204)
	}))
}
