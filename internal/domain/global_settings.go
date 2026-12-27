package domain

import (
	"fmt"
	"net/netip"
	"strings"
	"time"
)

type LogLevel string

const (
	LogDebug LogLevel = "debug"
	LogInfo  LogLevel = "info"
	LogWarn  LogLevel = "warn"
	LogError LogLevel = "error"
)

// GlobalSettings contains instance controls and defaults copied only at creation.
type GlobalSettings struct {
	InstanceName            string
	LogLevel                LogLevel
	MetricsEnabled          bool
	GracefulShutdownTimeout time.Duration

	DefaultAlgorithm       Algorithm
	DefaultConnectTimeout  time.Duration
	DefaultResponseTimeout time.Duration
	DefaultIdleTimeout     time.Duration
	DefaultBindAddress     string
	DefaultMaxConnections  uint32

	DefaultHealthCheckPolicyID *string
	DefaultRateLimitPolicyID   *string
	DefaultAffinityPolicyID    *string
	DefaultTLSPolicyID         *string
	UpdatedAt                  time.Time
}

func NewGlobalSettings() GlobalSettings {
	return GlobalSettings{
		InstanceName: "Lifeline", LogLevel: LogInfo, MetricsEnabled: true,
		GracefulShutdownTimeout: 30 * time.Second,
		DefaultAlgorithm:        AlgorithmRoundRobin,
		DefaultConnectTimeout:   5 * time.Second,
		DefaultResponseTimeout:  30 * time.Second,
		DefaultIdleTimeout:      time.Minute,
		DefaultBindAddress:      "0.0.0.0",
	}
}

func (s GlobalSettings) Validate() error {
	if strings.TrimSpace(s.InstanceName) == "" {
		return fmt.Errorf("instance name is required")
	}
	switch s.LogLevel {
	case LogDebug, LogInfo, LogWarn, LogError:
	default:
		return fmt.Errorf("invalid log level %q", s.LogLevel)
	}
	switch s.DefaultAlgorithm {
	case AlgorithmRoundRobin, AlgorithmWeightedRoundRobin, AlgorithmIPHash, AlgorithmLeastConnections, AlgorithmLeastResponseTime:
	default:
		return fmt.Errorf("invalid default algorithm %q", s.DefaultAlgorithm)
	}
	if s.GracefulShutdownTimeout <= 0 || s.DefaultIdleTimeout <= 0 || s.DefaultConnectTimeout <= 0 || s.DefaultResponseTimeout <= 0 {
		return fmt.Errorf("timeouts must be positive")
	}
	if s.DefaultBindAddress != BindDualStack {
		if _, err := netip.ParseAddr(s.DefaultBindAddress); err != nil {
			return fmt.Errorf("invalid default bind address: %w", err)
		}
	}
	for _, id := range []*string{s.DefaultHealthCheckPolicyID, s.DefaultRateLimitPolicyID, s.DefaultAffinityPolicyID, s.DefaultTLSPolicyID} {
		if id != nil && strings.TrimSpace(*id) == "" {
			return fmt.Errorf("default policy IDs must be nonempty or nil")
		}
	}
	return nil
}

// Copy the ID value without sharing a mutable pointer with the settings record.
func copyPolicyID(id *string) *string {
	if id == nil {
		return nil
	}
	value := *id
	return &value
}

func (s GlobalSettings) NewListener(mode TLSMode) Listener {
	l := Listener{IsEnabled: true, TLSMode: mode, BindAddress: s.DefaultBindAddress, IdleTimeout: s.DefaultIdleTimeout, MaxConnections: s.DefaultMaxConnections, RateLimitPolicyID: copyPolicyID(s.DefaultRateLimitPolicyID)}
	if mode == TLSTermination {
		l.TLSPolicyID = copyPolicyID(s.DefaultTLSPolicyID)
	}
	return l
}

func (s GlobalSettings) NewBackendPool(tlsEnabled bool) BackendPool {
	p := BackendPool{
		Servers: []BackendServer{}, IsEnabled: true, TLSEnabled: tlsEnabled,
		Algorithm: s.DefaultAlgorithm, ConnectTimeout: s.DefaultConnectTimeout, ResponseTimeout: s.DefaultResponseTimeout,
		MaxConnections:      s.DefaultMaxConnections,
		HealthCheckPolicyID: copyPolicyID(s.DefaultHealthCheckPolicyID),
		AffinityPolicyID:    copyPolicyID(s.DefaultAffinityPolicyID),
		RateLimitPolicyID:   copyPolicyID(s.DefaultRateLimitPolicyID),
	}
	if tlsEnabled {
		p.TLSPolicyID = copyPolicyID(s.DefaultTLSPolicyID)
	}
	return p
}

func (s GlobalSettings) NewBackendServer(poolID string) BackendServer {
	return BackendServer{PoolID: poolID, Weight: 1, IsEnabled: true, MaxConnections: s.DefaultMaxConnections, RateLimitPolicyID: copyPolicyID(s.DefaultRateLimitPolicyID)}
}

func (s GlobalSettings) NewHealthCheckPolicy(protocol Protocol, tlsEnabled bool) HealthCheckPolicy {
	p := NewHealthCheckPolicy(protocol)
	p.TLSEnabled = tlsEnabled
	if tlsEnabled {
		p.TLSPolicyID = copyPolicyID(s.DefaultTLSPolicyID)
	}
	return p
}
