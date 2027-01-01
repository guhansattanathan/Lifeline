package engine

import (
	"context"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/monitor"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

// Report includes live client counters and the readiness of TCP listeners.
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
	traffic := monitor.Traffic{ActiveConnections: active, TotalConnections: total,
		BytesReceived: r.traffic.Received.Load(), BytesSent: r.traffic.Sent.Load(), TotalErrors: r.traffic.Errors.Load()}
	status := monitor.Status{
		Source: "engine", State: "configured", InstanceName: cfg.Settings.InstanceName,
		StartedAt: r.started.UTC(), UptimeSeconds: uint64(time.Since(r.started) / time.Second),
		MetricsEnabled: cfg.Settings.MetricsEnabled, Listeners: len(cfg.Listeners), BackendPools: len(cfg.Pools),
	}
	pools, err := cfg.backends.Report(ctx)
	if err != nil {
		return monitor.Report{}, err
	}
	ready := make(map[string]bool, len(pools))
	for i, pool := range pools {
		status.BackendServers += len(pool.Servers)
		check := cfg.Pools[i].Check
		for _, server := range pool.Servers {
			if server.Health == "healthy" || (server.Health == "unknown" && (check == nil || !check.ActiveEnabled)) {
				ready[pool.ID] = true
				break
			}
		}
	}
	for _, l := range cfg.Listeners {
		if l.IsEnabled {
			status.EnabledListeners++
			if l.Protocol == domain.ProtocolTCP && ready[l.DefaultPoolID] {
				status.ServingTraffic = true
				status.State = "running"
			}
		}
	}
	return monitor.Report{Status: status, Pools: pools, Traffic: traffic}, nil
}
