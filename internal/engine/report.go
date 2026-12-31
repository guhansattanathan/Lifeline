package engine

import (
	"context"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/monitor"
)

// Report describes configured capacity. Until proxies and health probes are
// running, enabled endpoints have unknown health and traffic is not served.
func (r *Runtime) Report(ctx context.Context) (monitor.Report, error) {
	if err := ctx.Err(); err != nil {
		return monitor.Report{}, err
	}
	cfg, err := r.acquire()
	if err != nil {
		return monitor.Report{}, err
	}
	defer r.release()

	active, total := r.listeners.Connections()
	traffic := monitor.Traffic{ActiveConnections: active, TotalConnections: total}
	status := monitor.Status{
		Source: "engine", State: "configured", InstanceName: cfg.Settings.InstanceName,
		StartedAt: r.started.UTC(), UptimeSeconds: uint64(time.Since(r.started) / time.Second),
		MetricsEnabled: cfg.Settings.MetricsEnabled, Listeners: len(cfg.Listeners), BackendPools: len(cfg.Pools),
	}
	for _, l := range cfg.Listeners {
		if l.IsEnabled {
			status.EnabledListeners++
		}
	}
	pools, err := cfg.backends.Report(ctx)
	if err != nil {
		return monitor.Report{}, err
	}
	for _, pool := range pools {
		status.BackendServers += len(pool.Servers)
	}
	return monitor.Report{Status: status, Pools: pools, Traffic: traffic}, nil
}
