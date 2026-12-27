package domain

import "time"

// Algorithm selects a server from the eligible members of a pool.
type Algorithm string

const (
	AlgorithmRoundRobin         Algorithm = "round_robin"
	AlgorithmWeightedRoundRobin Algorithm = "weighted_round_robin"
	AlgorithmIPHash             Algorithm = "ip_hash"
	AlgorithmLeastConnections   Algorithm = "least_connections"
	AlgorithmLeastResponseTime  Algorithm = "least_response_time"
)

// BackendPool groups servers that share a protocol and traffic policies.
type BackendPool struct {
	ID                  string
	Name                string
	Description         string
	Servers             []BackendServer
	Protocol            Protocol
	Algorithm           Algorithm
	HealthCheckPolicyID *string
	AffinityPolicyID    *string
	RateLimitPolicyID   *string
	TLSEnabled          bool // Initiate a separate TLS session to the backend.
	TLSPolicyID         *string
	ConnectTimeout      time.Duration
	ResponseTimeout     time.Duration // HTTP only.
	MaxConnections      uint32        // Pool-wide limit. Zero means unlimited.
	IsEnabled           bool
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

// NewBackendPool supplies defaults before applying user settings.
func NewBackendPool() BackendPool {
	return BackendPool{
		Servers:         []BackendServer{},
		Algorithm:       AlgorithmRoundRobin,
		ConnectTimeout:  5 * time.Second,
		ResponseTimeout: 30 * time.Second,
		IsEnabled:       true,
	}
}

// CompatibleWith checks protocol and TLS compatibility for a default or routed pool.
// The listener and pool must also be validated individually.
func (p BackendPool) CompatibleWith(l Listener) bool {
	if p.Protocol != l.Protocol || l.Mode() == "" {
		return false
	}
	switch l.TLSMode {
	case TLSDisabled, TLSTermination:
		return true
	case TLSPassthrough:
		return p.Protocol == ProtocolTCP && !p.TLSEnabled
	default:
		return false
	}
}
