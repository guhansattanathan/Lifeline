package domain

import (
	"fmt"
	"strings"
	"time"
)

type RateLimitAlgorithm string
type RateLimitScope string

const (
	RateLimitTokenBucket RateLimitAlgorithm = "token_bucket"
	RateLimitGlobal      RateLimitScope     = "global"
	RateLimitPerIP       RateLimitScope     = "per_ip"
	RateLimitPerHeader   RateLimitScope     = "per_header"
)

// RateLimitPolicy stores shared settings. Each attachment owns its own buckets.
type RateLimitPolicy struct {
	ID          string
	Name        string
	Description string
	Algorithm   RateLimitAlgorithm
	Limit       uint32
	Interval    time.Duration
	Burst       uint32 // Additional capacity above Limit.
	Scope       RateLimitScope
	HeaderName  string
	IsEnabled   bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func NewRateLimitPolicy() RateLimitPolicy {
	return RateLimitPolicy{Algorithm: RateLimitTokenBucket, Limit: 100, Interval: time.Second, Scope: RateLimitGlobal, IsEnabled: true}
}

// Capacity widens both operands so large configured limits cannot wrap.
func (p RateLimitPolicy) Capacity() uint64 {
	return uint64(p.Limit) + uint64(p.Burst)
}

func (p RateLimitPolicy) Validate() error {
	if strings.TrimSpace(p.Name) == "" {
		return fmt.Errorf("rate limit policy requires a name")
	}
	if p.Algorithm != RateLimitTokenBucket {
		return fmt.Errorf("unsupported rate limit algorithm %q", p.Algorithm)
	}
	if p.Limit == 0 || p.Interval <= 0 {
		return fmt.Errorf("limit and interval must be positive")
	}
	switch p.Scope {
	case RateLimitGlobal, RateLimitPerIP:
		if p.HeaderName != "" {
			return fmt.Errorf("header name requires per_header scope")
		}
	case RateLimitPerHeader:
		if p.HeaderName == "" {
			return fmt.Errorf("per_header requires a header name")
		}
		// HTTP field names are ASCII tokens (RFC 9110, sections 5.1 and 5.6.2).
		for _, c := range p.HeaderName {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("!#$%&'*+-.^_\x60|~", c)) {
				return fmt.Errorf("invalid HTTP header name")
			}
		}
	default:
		return fmt.Errorf("unsupported rate limit scope %q", p.Scope)
	}
	return nil
}

// ValidateForProtocol uses the parent pool's protocol for a server membership.
func (p RateLimitPolicy) ValidateForProtocol(protocol Protocol) error {
	if err := p.Validate(); err != nil {
		return err
	}
	if protocol != ProtocolTCP && protocol != ProtocolHTTP {
		return fmt.Errorf("unknown protocol %q", protocol)
	}
	if protocol == ProtocolTCP && p.Scope == RateLimitPerHeader {
		return fmt.Errorf("per_header requires HTTP")
	}
	return nil
}
