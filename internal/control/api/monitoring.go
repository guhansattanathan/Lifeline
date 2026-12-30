package api

import (
	"net/http"

	"github.com/guhansattanathan/LifelineLB/internal/control/auth"
	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/control/monitor"
)

const metricsPath = "/api/v1/metrics"

func registerMonitoring(mux *http.ServeMux, sessions *auth.Manager, manager *config.Manager) {
	provider := manager.Monitoring()
	route := func(path string, render func(http.ResponseWriter, *http.Request, monitor.Report)) {
		handler := localOnly(requireSession(sessions, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" && r.Method != "HEAD" {
				w.Header().Set("Allow", "GET, HEAD")
				writeError(w, 405, "method_not_allowed", "Method not allowed.")
				return
			}
			if provider == nil {
				writeError(w, 503, "runtime_unavailable", "Runtime monitoring is unavailable.")
				return
			}
			report, err := provider.Report(r.Context())
			if err != nil {
				writeError(w, 503, "runtime_unavailable", "Runtime monitoring is unavailable.")
				return
			}
			render(w, r, report)
		}))
		mux.Handle(path, audited(manager, sessions, path, auditPolling, handler))
	}
	route("/api/v1/status", func(w http.ResponseWriter, _ *http.Request, report monitor.Report) {
		WriteJSON(w, 200, report.Status)
	})
	route("/api/v1/stats", func(w http.ResponseWriter, _ *http.Request, report monitor.Report) {
		WriteJSON(w, 200, struct {
			Source string `json:"source"`
			monitor.Traffic
		}{report.Status.Source, report.Traffic})
	})
	route(poolsPath+"/{pool}/health", func(w http.ResponseWriter, r *http.Request, report monitor.Report) {
		for _, pool := range report.Pools {
			if pool.ID == r.PathValue("pool") {
				WriteJSON(w, 200, struct {
					Source string `json:"source"`
					monitor.Pool
				}{report.Status.Source, pool})
				return
			}
		}
		writeError(w, 404, "not_found", "Backend pool not found.")
	})
	route(metricsPath, func(w http.ResponseWriter, _ *http.Request, report monitor.Report) {
		if !report.Status.MetricsEnabled {
			writeError(w, 404, "metrics_disabled", "Prometheus metrics are disabled.")
			return
		}
		writeMetrics(w, report)
	})
	// The session cookie is scoped to /api/v1/. Keep the conventional scrape
	// URL available without exposing the cookie to unrelated localhost paths.
	mux.Handle("/metrics", localOnly(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" && r.Method != "HEAD" {
			w.Header().Set("Allow", "GET, HEAD")
			writeError(w, 405, "method_not_allowed", "Method not allowed.")
			return
		}
		http.Redirect(w, r, metricsPath, http.StatusTemporaryRedirect)
	})))
}
