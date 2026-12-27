package domain

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// HealthCheckPolicy defines shared settings. Each pool member has its own runtime health.
type HealthCheckPolicy struct {
	ID                  string
	Name                string
	Description         string
	Protocol            Protocol
	TLSEnabled          bool
	TLSPolicyID         *string
	Interval            time.Duration
	Timeout             time.Duration
	HealthyThreshold    uint16
	UnhealthyThreshold  uint16
	Path                string
	Method              string
	ExpectedStatusCodes []uint16
	Port                *uint16
	ActiveEnabled       bool
	PassiveEnabled      bool
	IsEnabled           bool
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

// NewHealthCheckPolicy takes the probe protocol independently of the pool protocol.
func NewHealthCheckPolicy(protocol Protocol) HealthCheckPolicy {
	p := HealthCheckPolicy{
		Protocol:           protocol,
		Interval:           5 * time.Second,
		Timeout:            2 * time.Second,
		HealthyThreshold:   2,
		UnhealthyThreshold: 3,
		ActiveEnabled:      true,
		PassiveEnabled:     true,
		IsEnabled:          true,
	}
	if protocol == ProtocolHTTP {
		p.Path = "/health"
		p.Method = http.MethodGet
		p.ExpectedStatusCodes = []uint16{http.StatusOK}
	}
	return p
}

// ProbePort resolves an optional override separately for each pool member.
func (p HealthCheckPolicy) ProbePort(server BackendServer) uint16 {
	if p.Port != nil {
		return *p.Port
	}
	return server.Port
}

// Validate checks settings without sending a probe.
func (p HealthCheckPolicy) Validate() error {
	if strings.TrimSpace(p.Name) == "" {
		return fmt.Errorf("health check policy requires a name")
	}
	if p.Protocol != ProtocolTCP && p.Protocol != ProtocolHTTP {
		return fmt.Errorf("unsupported health check protocol %q", p.Protocol)
	}
	if p.HealthyThreshold == 0 || p.UnhealthyThreshold == 0 {
		return fmt.Errorf("health thresholds must be positive")
	}
	if p.TLSPolicyID != nil && (!p.TLSEnabled || strings.TrimSpace(*p.TLSPolicyID) == "") {
		return fmt.Errorf("a probe TLS policy requires TLS and a nonempty policy ID")
	}
	if !p.ActiveEnabled {
		return nil
	}
	if p.Interval <= 0 || p.Timeout <= 0 {
		return fmt.Errorf("probe interval and timeout must be positive")
	}
	if p.Port != nil && *p.Port == 0 {
		return fmt.Errorf("probe port must be positive")
	}
	if p.Protocol == ProtocolTCP {
		return nil
	}
	if _, err := url.ParseRequestURI(p.Path); err != nil || !strings.HasPrefix(p.Path, "/") {
		return fmt.Errorf("HTTP probe requires a valid path starting with /")
	}
	if p.Method == "" {
		return fmt.Errorf("HTTP probe requires a method")
	}
	if _, err := http.NewRequest(p.Method, "/", nil); err != nil {
		return fmt.Errorf("invalid HTTP probe method: %w", err)
	}
	if len(p.ExpectedStatusCodes) == 0 {
		return fmt.Errorf("HTTP probe requires at least one expected status code")
	}
	for _, code := range p.ExpectedStatusCodes {
		if code < 100 || code > 599 {
			return fmt.Errorf("invalid HTTP status code %d", code)
		}
	}
	return nil
}
