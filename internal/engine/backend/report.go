package backend

import (
	"context"

	"github.com/guhansattanathan/LifelineLB/internal/control/monitor"
)

// Report copies observations in configuration order. Capacity affects which
// tier is in use, but a busy server is not an unhealthy server.
func (g *Generation) Report(ctx context.Context) ([]monitor.Pool, error) {
	g.manager.mu.RLock()
	defer g.manager.mu.RUnlock()
	out := make([]monitor.Pool, 0, len(g.ordered))
	for _, p := range g.ordered {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		pool := monitor.Pool{ID: p.spec.ID, Name: p.spec.Name, Servers: make([]monitor.Server, 0, len(p.members))}
		pool.ActiveConnections = g.manager.pools[p.spec.ID]
		var primary, backup, unknown bool
		for _, v := range p.members {
			s := v.spec
			server := monitor.Server{ID: s.ID, Name: s.Name, Address: s.Address, Port: s.Port, Backup: s.IsBackup, Health: "disabled"}
			server.ActiveConnections = g.manager.servers[v.key]
			if p.spec.IsEnabled && s.IsEnabled {
				pool.EnabledServers++
				switch {
				case v.draining:
					server.Health = "draining"
				case v.health.Status == Healthy:
					server.Health = "healthy"
					pool.HealthyServers++
				case v.health.Status == Unhealthy:
					server.Health = "unhealthy"
				default:
					server.Health = "unknown"
					unknown = true
				}
				if p.available(v) {
					if s.IsBackup {
						backup = true
					} else {
						primary = true
					}
				}
			}
			pool.Servers = append(pool.Servers, server)
		}
		pool.UsingBackup = p.hasRoom() && !primary && backup
		switch {
		case !p.spec.IsEnabled:
			pool.Health = "disabled"
		case len(p.members) == 0:
			pool.Health = "empty"
		case pool.HealthyServers == 0 && unknown:
			pool.Health = "unknown"
		case pool.HealthyServers == 0:
			pool.Health = "unavailable"
		case pool.HealthyServers < pool.EnabledServers || pool.UsingBackup:
			pool.Health = "degraded"
		default:
			pool.Health = "healthy"
		}
		out = append(out, pool)
	}
	return out, nil
}
