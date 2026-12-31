// Package monitor defines the read-only monitoring contract for traffic runtimes.
package monitor

import (
	"context"
	"time"
)

// Provider returns one consistent observation, independent of subsequent updates.
type Provider interface {
	Report(context.Context) (Report, error)
}

type Report struct {
	Status  Status
	Traffic Traffic
	Pools   []Pool
}

type Status struct {
	Source           string    `json:"source"`
	InstanceName     string    `json:"instance_name"`
	State            string    `json:"state"`
	ServingTraffic   bool      `json:"serving_traffic"`
	StartedAt        time.Time `json:"started_at"`
	UptimeSeconds    uint64    `json:"uptime_seconds"`
	MetricsEnabled   bool      `json:"metrics_enabled"`
	Listeners        int       `json:"listeners"`
	EnabledListeners int       `json:"enabled_listeners"`
	BackendPools     int       `json:"backend_pools"`
	BackendServers   int       `json:"backend_servers"`
}

type Traffic struct {
	ActiveConnections uint64 `json:"active_connections"`
	TotalConnections  uint64 `json:"total_connections"`
	TotalRequests     uint64 `json:"total_requests"`
	TotalErrors       uint64 `json:"total_errors"`
	BytesReceived     uint64 `json:"bytes_received"`
	BytesSent         uint64 `json:"bytes_sent"`
}

type Pool struct {
	ActiveConnections uint64   `json:"active_connections"`
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	Health            string   `json:"health"`
	HealthyServers    int      `json:"healthy_servers"`
	EnabledServers    int      `json:"enabled_servers"`
	UsingBackup       bool     `json:"using_backup"`
	Servers           []Server `json:"servers"`
}

type Server struct {
	ActiveConnections uint64 `json:"active_connections"`
	ID                string `json:"id"`
	Name              string `json:"name"`
	Address           string `json:"address"`
	Port              uint16 `json:"port"`
	Backup            bool   `json:"is_backup"`
	Health            string `json:"health"`
}
