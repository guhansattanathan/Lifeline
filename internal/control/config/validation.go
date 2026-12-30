package config

import (
	"errors"
	"fmt"
	"net/netip"
	"strings"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

var (
	ErrInvalidConfiguration = errors.New("invalid configuration")
	ErrDuplicateID          = errors.New("duplicate resource ID")
	ErrBindingConflict      = errors.New("listener binding conflict")
)

// Validate checks resource IDs, bindings and configuration dependencies
// without modifying the snapshot or opening sockets.
func Validate(cfg *Snapshot) error {
	if cfg == nil {
		return fmt.Errorf("%w: nil snapshot", ErrInvalidConfiguration)
	}
	if err := validateResourceIDs(cfg); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidConfiguration, err)
	}
	if err := validateBindings(cfg.Listeners); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidConfiguration, err)
	}
	policies := indexPolicies(cfg)
	if err := validateSettings(cfg.Settings, policies); err != nil {
		return fmt.Errorf("%w: global settings: %w", ErrInvalidConfiguration, err)
	}
	pools := make(map[string]*domain.BackendPool, len(cfg.Pools))
	for i := range cfg.Pools {
		p := &cfg.Pools[i]
		pools[p.ID] = p
	}
	if err := validateListeners(cfg, policies, pools); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidConfiguration, err)
	}
	if err := validateBackendPools(cfg, policies); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidConfiguration, err)
	}
	if err := validateRouting(cfg.RoutingPolicies, pools); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidConfiguration, err)
	}
	if err := validateTLS(cfg); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidConfiguration, err)
	}
	if err := validatePolicies(cfg, policies); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidConfiguration, err)
	}
	return nil
}

type policyIndex struct {
	checks   map[string]*domain.HealthCheckPolicy
	affinity map[string]*domain.AffinityPolicy
	tls      map[string]*domain.TLSPolicy
	limits   map[string]*domain.RateLimitPolicy
}

func indexPolicies(cfg *Snapshot) policyIndex {
	idx := policyIndex{
		checks:   make(map[string]*domain.HealthCheckPolicy, len(cfg.HealthCheckPolicies)),
		affinity: make(map[string]*domain.AffinityPolicy, len(cfg.AffinityPolicies)),
		tls:      make(map[string]*domain.TLSPolicy, len(cfg.TLSPolicies)),
		limits:   make(map[string]*domain.RateLimitPolicy, len(cfg.RateLimitPolicies)),
	}
	for i := range cfg.HealthCheckPolicies {
		p := &cfg.HealthCheckPolicies[i]
		idx.checks[p.ID] = p
	}
	for i := range cfg.AffinityPolicies {
		p := &cfg.AffinityPolicies[i]
		idx.affinity[p.ID] = p
	}
	for i := range cfg.TLSPolicies {
		p := &cfg.TLSPolicies[i]
		idx.tls[p.ID] = p
	}
	for i := range cfg.RateLimitPolicies {
		p := &cfg.RateLimitPolicies[i]
		idx.limits[p.ID] = p
	}
	return idx
}

func (idx policyIndex) validateRateLimit(id *string, protocol domain.Protocol) error {
	if id == nil {
		return nil
	}
	p := idx.limits[*id]
	if p == nil {
		return fmt.Errorf("rate limit policy %q not found", *id)
	}
	if err := p.ValidateForProtocol(protocol); err != nil {
		return fmt.Errorf("rate limit policy %q: %w", p.ID, err)
	}
	return nil
}

// IDs are unique per resource type, including across all parents for servers and rules.
func validateResourceIDs(cfg *Snapshot) error {
	type key struct{ kind, id string }
	seen := make(map[key]struct{})
	add := func(kind, id string) error {
		if strings.TrimSpace(id) == "" {
			return fmt.Errorf("%s has an empty ID", kind)
		}
		k := key{kind, id}
		if _, exists := seen[k]; exists {
			return fmt.Errorf("%w: %s %q", ErrDuplicateID, kind, id)
		}
		seen[k] = struct{}{}
		return nil
	}
	for _, v := range cfg.Certificates {
		if err := add("certificate", v.ID); err != nil {
			return err
		}

	}
	for _, v := range cfg.TLSPolicies {
		if err := add("TLS policy", v.ID); err != nil {
			return err
		}

	}
	for _, v := range cfg.HealthCheckPolicies {
		if err := add("health check policy", v.ID); err != nil {
			return err
		}

	}
	for _, v := range cfg.RateLimitPolicies {
		if err := add("rate limit policy", v.ID); err != nil {
			return err
		}

	}
	for _, v := range cfg.AffinityPolicies {
		if err := add("affinity policy", v.ID); err != nil {
			return err
		}

	}
	for _, v := range cfg.Pools {
		if err := add("backend pool", v.ID); err != nil {
			return err
		}
		for _, child := range v.Servers {
			if err := add("backend server", child.ID); err != nil {
				return err
			}
		}
	}
	for _, v := range cfg.RoutingPolicies {
		if err := add("routing policy", v.ID); err != nil {
			return err
		}
		for _, child := range v.Rules {
			if err := add("routing rule", child.ID); err != nil {
				return err
			}
		}
	}
	for _, v := range cfg.Listeners {
		if err := add("listener", v.ID); err != nil {
			return err
		}

	}
	return nil
}

func validateBindings(listeners []domain.Listener) error {
	// HTTP and TCP share the same TCP socket namespace.
	type binding struct {
		id   string
		addr netip.Addr
	}
	ports := make(map[uint16][]binding)
	for _, l := range listeners {
		if !l.IsEnabled {
			continue
		}
		if l.Port == 0 {
			return fmt.Errorf("listener %q: port must be nonzero", l.ID)
		}
		// The zero address represents the dual-stack wildcard only.
		var addr netip.Addr
		if l.BindAddress != domain.BindDualStack {
			parsed, err := netip.ParseAddr(l.BindAddress)
			if err != nil {
				return fmt.Errorf("listener %q: invalid bind address: %w", l.ID, err)
			}
			addr = parsed.Unmap()
		}
		for _, other := range ports[l.Port] {
			if bindingsOverlap(addr, other.addr) {
				return fmt.Errorf("%w: listeners %q and %q on port %d", ErrBindingConflict, other.id, l.ID, l.Port)
			}
		}
		ports[l.Port] = append(ports[l.Port], binding{l.ID, addr})
	}
	return nil
}

func bindingsOverlap(a, b netip.Addr) bool {
	if !a.IsValid() || !b.IsValid() {
		return true
	}
	return a.BitLen() == b.BitLen() && (a == b || a.IsUnspecified() || b.IsUnspecified())
}
