// Package mock simulates a runtime without opening sockets or probing backends.
package mock

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/control/monitor"
)

var _ config.Runtime = (*Runtime)(nil)
var _ monitor.Provider = (*Runtime)(nil)

type Runtime struct {
	mu        sync.RWMutex
	started   time.Time
	active    *monitor.Report
	traffic   monitor.Traffic
	unhealthy map[string]bool
}

func New() *Runtime {
	return &Runtime{started: time.Now(), unhealthy: make(map[string]bool)}
}

// SetTraffic and SetUnhealthy supply deterministic fixtures for tests and demos.
func (m *Runtime) SetTraffic(t monitor.Traffic) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.traffic = t
}

func (m *Runtime) SetUnhealthy(serverID string, down bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if down {
		m.unhealthy[serverID] = true
	} else {
		delete(m.unhealthy, serverID)
	}
}

type prepared struct {
	runtime *Runtime
	next    *monitor.Report
}

func (p *prepared) Activate() {
	p.runtime.mu.Lock()
	defer p.runtime.mu.Unlock()
	p.runtime.active = p.next
	p.next = nil
}

func (p *prepared) Discard() { p.next = nil }

// Prepare projects only monitoring fields. The mock never retains certificates,
// private keys, routing headers or a reference to the configuration snapshot.
func (m *Runtime) Prepare(ctx context.Context, c *config.Snapshot) (config.PreparedConfig, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	status := monitor.Status{Source: "mock", InstanceName: c.Settings.InstanceName, State: "simulated", StartedAt: m.started.UTC(), MetricsEnabled: c.Settings.MetricsEnabled, Listeners: len(c.Listeners), BackendPools: len(c.Pools)}
	for _, l := range c.Listeners {
		if l.IsEnabled {
			status.EnabledListeners++
		}
	}
	pools := make([]monitor.Pool, 0, len(c.Pools))
	for _, p := range c.Pools {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		pool := monitor.Pool{ID: p.ID, Name: p.Name, Servers: make([]monitor.Server, 0, len(p.Servers))}
		if !p.IsEnabled {
			pool.Health = "disabled"
		}
		status.BackendServers += len(p.Servers)
		for _, b := range p.Servers {
			server := monitor.Server{ID: b.ID, Name: b.Name, Address: b.Address, Port: b.Port, Backup: b.IsBackup, Health: "disabled"}
			if p.IsEnabled && b.IsEnabled {
				server.Health = "healthy"
				pool.EnabledServers++
			}
			pool.Servers = append(pool.Servers, server)
		}
		pools = append(pools, pool)
	}
	return &prepared{runtime: m, next: &monitor.Report{Status: status, Pools: pools}}, nil
}

func (m *Runtime) Report(ctx context.Context) (monitor.Report, error) {
	if err := ctx.Err(); err != nil {
		return monitor.Report{}, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.active == nil {
		return monitor.Report{}, errors.New("mock runtime has no active configuration")
	}
	report := monitor.Report{Status: m.active.Status, Traffic: m.traffic, Pools: make([]monitor.Pool, len(m.active.Pools))}
	report.Status.UptimeSeconds = uint64(time.Since(m.started) / time.Second)
	for i, p := range m.active.Pools {
		if err := ctx.Err(); err != nil {
			return monitor.Report{}, err
		}
		p.Servers = append([]monitor.Server{}, p.Servers...)
		primary := false
		for j, b := range p.Servers {
			if b.Health == "disabled" {
				continue
			}
			if m.unhealthy[b.ID] {
				p.Servers[j].Health = "unhealthy"
				continue
			}
			p.HealthyServers++
			if !b.Backup {
				primary = true
			}
		}
		p.UsingBackup = !primary && p.HealthyServers > 0
		if p.Health != "disabled" {
			switch {
			case len(p.Servers) == 0:
				p.Health = "empty"
			case p.HealthyServers == 0:
				p.Health = "unavailable"
			case p.HealthyServers < p.EnabledServers || p.UsingBackup:
				p.Health = "degraded"
			default:
				p.Health = "healthy"
			}
		}
		report.Pools[i] = p
	}
	return report, nil
}
