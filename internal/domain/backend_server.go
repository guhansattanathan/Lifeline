package domain

import "time"

// BackendServer represents one endpoint's membership in one backend pool.
type BackendServer struct {
	ID                string
	Name              string
	Description       string
	PoolID            string
	Address           string // IP literal or hostname without a port.
	Port              uint16
	Weight            uint16
	RateLimitPolicyID *string
	MaxConnections    uint32 // Zero means no per-membership limit.
	IsEnabled         bool
	IsBackup          bool // Eligible only when no primary is eligible.
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// NewBackendServer applies defaults for a member of the given pool.
func NewBackendServer(poolID string) BackendServer {
	return BackendServer{PoolID: poolID, Weight: 1, IsEnabled: true}
}
