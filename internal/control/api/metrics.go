package api

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/guhansattanathan/LifelineLB/internal/control/monitor"
)

var metricEscape = strings.NewReplacer(`\`, `\\`, "\n", `\n`, `"`, `\"`)

// Prometheus text exposition 0.0.4. Only stable IDs are used as resource labels.
func writeMetrics(w http.ResponseWriter, report monitor.Report) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	var b strings.Builder
	source := metricEscape.Replace(report.Status.Source)
	metric := func(name, kind, help string, value uint64) {
		fmt.Fprintf(&b, "# HELP lifeline_%s %s\n# TYPE lifeline_%s %s\nlifeline_%s{source=\"%s\"} %d\n", name, help, name, kind, name, source, value)
	}
	status, t := report.Status, report.Traffic
	metric("uptime_seconds", "gauge", "Runtime uptime in seconds.", status.UptimeSeconds)
	metric("listeners_enabled", "gauge", "Configured enabled listeners.", uint64(status.EnabledListeners))
	metric("backend_pools", "gauge", "Configured backend pools.", uint64(status.BackendPools))
	metric("backend_servers", "gauge", "Configured backend server memberships.", uint64(status.BackendServers))
	metric("active_connections", "gauge", "Currently active traffic connections.", t.ActiveConnections)
	metric("connections_total", "counter", "Accepted traffic connections.", t.TotalConnections)
	metric("requests_total", "counter", "HTTP requests received.", t.TotalRequests)
	metric("errors_total", "counter", "Traffic errors.", t.TotalErrors)
	metric("bytes_received_total", "counter", "Bytes received from clients.", t.BytesReceived)
	metric("bytes_sent_total", "counter", "Bytes sent to clients.", t.BytesSent)
	b.WriteString("# HELP lifeline_backend_healthy Whether the backend is healthy and enabled.\n# TYPE lifeline_backend_healthy gauge\n")
	for _, p := range report.Pools {
		for _, s := range p.Servers {
			value := 0
			if s.Health == "healthy" {
				value = 1
			}
			fmt.Fprintf(&b, "lifeline_backend_healthy{source=\"%s\",pool_id=\"%s\",server_id=\"%s\"} %d\n", source, metricEscape.Replace(p.ID), metricEscape.Replace(s.ID), value)
		}
	}
	_, _ = w.Write([]byte(b.String()))
}
