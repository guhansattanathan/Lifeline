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

	r.mu.Lock()
	traffic := monitor.Traffic{TotalConnections: r.listeners.total}
	for _, count := range r.listeners.connections {
		traffic.ActiveConnections += count
	}
	r.mu.Unlock()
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
	pools := make([]monitor.Pool, 0, len(cfg.Pools))
	for _, p := range cfg.Pools {
		if err := ctx.Err(); err != nil {
			return monitor.Report{}, err
		}
		pool := monitor.Pool{ID: p.ID, Name: p.Name, Health: "unknown", Servers: make([]monitor.Server, 0, len(p.Servers))}
		status.BackendServers += len(p.Servers)
		for _, s := range p.Servers {
			server := monitor.Server{ID: s.ID, Name: s.Name, Address: s.Address, Port: s.Port, Backup: s.IsBackup, Health: "disabled"}
			if p.IsEnabled && s.IsEnabled {
				server.Health = "unknown"
				pool.EnabledServers++
			}
			pool.Servers = append(pool.Servers, server)
		}
		switch {
		case !p.IsEnabled:
			pool.Health = "disabled"
		case len(p.Servers) == 0:
			pool.Health = "empty"
		case pool.EnabledServers == 0:
			pool.Health = "unavailable"
		}
		pools = append(pools, pool)
	}
	return monitor.Report{Status: status, Pools: pools, Traffic: traffic}, nil
}
