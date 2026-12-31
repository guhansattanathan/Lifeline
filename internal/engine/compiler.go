package engine

import (
	"cmp"
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

// compiledConfig owns one immutable generation. Slices retain configuration
// order for monitoring. Traffic follows direct links, never persisted IDs.
type compiledConfig struct {
	Settings  domain.GlobalSettings
	Listeners []compiledListener
	Pools     []compiledPool
}

type compiledListener struct {
	domain.Listener
	Network, Endpoint string
	Default           *compiledPool
	Routes            []compiledRule
	Limit             *domain.RateLimitPolicy
	TLS               *tls.Config
}

type compiledRule struct {
	domain.RoutingRule
	Target *compiledPool
}

type compiledPool struct {
	domain.BackendPool
	Servers         []compiledServer
	Primary, Backup []*compiledServer
	Check           *domain.HealthCheckPolicy
	ProbeTLS, TLS   *tls.Config
	Affinity        *domain.AffinityPolicy
	Limit           *domain.RateLimitPolicy
}

type compiledServer struct {
	domain.BackendServer
	Endpoint, ProbeEndpoint string
	Limit                   *domain.RateLimitPolicy
}

func endpoint(host string, port uint16) string {
	return net.JoinHostPort(host, strconv.Itoa(int(port)))
}

func lookup[T any](index map[string]*T, id *string) *T {
	if id == nil {
		return nil
	}
	return index[*id]
}

// Only explicit attachments are effective. Global defaults apply at creation.
func (r *Runtime) compile(ctx context.Context, src *config.Snapshot) (*compiledConfig, error) {
	// Prepare can also be called directly, outside the control manager.
	if err := config.Validate(src); err != nil {
		return nil, err
	}
	cfg := src.Clone()
	out := &compiledConfig{Settings: cfg.Settings, Pools: make([]compiledPool, len(cfg.Pools)), Listeners: make([]compiledListener, len(cfg.Listeners))}
	tlsPlans := newTLSPlans(cfg, r.keys)
	limits := make(map[string]*domain.RateLimitPolicy)
	for i := range cfg.RateLimitPolicies {
		v := &cfg.RateLimitPolicies[i]
		if v.IsEnabled {
			limits[v.ID] = v
		}
	}
	pools, err := out.compilePools(ctx, cfg, tlsPlans, limits)
	if err != nil {
		return nil, err
	}
	routes, err := compileRoutes(ctx, cfg.RoutingPolicies, pools)
	if err != nil {
		return nil, err
	}
	if err := out.compileListeners(ctx, cfg.Listeners, pools, routes, limits, tlsPlans); err != nil {
		return nil, err
	}
	return out, nil
}

func (out *compiledConfig) compilePools(ctx context.Context, cfg *config.Snapshot, tlsPlans *tlsPlans, limits map[string]*domain.RateLimitPolicy) (map[string]*compiledPool, error) {
	checks := make(map[string]*domain.HealthCheckPolicy)
	for i := range cfg.HealthCheckPolicies {
		v := &cfg.HealthCheckPolicies[i]
		if v.IsEnabled {
			checks[v.ID] = v
		}
	}
	affinity := make(map[string]*domain.AffinityPolicy)
	for i := range cfg.AffinityPolicies {
		v := &cfg.AffinityPolicies[i]
		if v.IsEnabled {
			affinity[v.ID] = v
		}
	}
	pools := make(map[string]*compiledPool, len(cfg.Pools))
	for i, p := range cfg.Pools {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		switch p.Algorithm {
		case domain.AlgorithmRoundRobin, domain.AlgorithmWeightedRoundRobin, domain.AlgorithmIPHash, domain.AlgorithmLeastConnections, domain.AlgorithmLeastResponseTime:
		default:
			return nil, fmt.Errorf("pool %q: unsupported algorithm %q", p.ID, p.Algorithm)
		}
		pool := &out.Pools[i]
		pools[p.ID] = pool
		pool.BackendPool = p
		pool.BackendPool.Servers = nil
		pool.Limit = lookup(limits, p.RateLimitPolicyID)
		pool.Affinity = lookup(affinity, p.AffinityPolicyID)
		pool.Check = lookup(checks, p.HealthCheckPolicyID)
		var err error
		if p.TLSEnabled {
			pool.TLS, err = tlsPlans.client(p.TLSPolicyID)
			if err != nil {
				return nil, err
			}
		}
		if check := pool.Check; check != nil && check.TLSEnabled {
			pool.ProbeTLS, err = tlsPlans.client(check.TLSPolicyID)
			if err != nil {
				return nil, err
			}
		}
		pool.Servers = make([]compiledServer, len(p.Servers))
		for j, s := range p.Servers {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			server := &pool.Servers[j]
			server.BackendServer = s
			server.Limit = lookup(limits, s.RateLimitPolicyID)
			if !p.IsEnabled || !s.IsEnabled {
				continue
			}
			if !domain.ValidHost(s.Address) || s.Port == 0 || s.Weight == 0 {
				return nil, fmt.Errorf("pool %q server %q: invalid address, port or weight", p.ID, s.ID)
			}
			server.Endpoint = endpoint(s.Address, s.Port)
			if check := pool.Check; check != nil && check.ActiveEnabled {
				server.ProbeEndpoint = endpoint(s.Address, check.ProbePort(s))
			}
			if s.IsBackup {
				pool.Backup = append(pool.Backup, server)
			} else {
				pool.Primary = append(pool.Primary, server)
			}
		}
	}

	return pools, nil
}

func compileRoutes(ctx context.Context, policies []domain.RoutingPolicy, pools map[string]*compiledPool) (map[string][]compiledRule, error) {
	routes := make(map[string][]compiledRule)
	for _, policy := range policies {
		if !policy.IsEnabled {
			continue
		}
		var rules []compiledRule
		for _, rule := range policy.Rules {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if !rule.IsEnabled {
				continue
			}
			headers := make(map[string]string, len(rule.Headers))
			for name, value := range rule.Headers {
				headers[strings.ToLower(name)] = value
			}
			rule.Headers = headers
			rule.Host = strings.ToLower(rule.Host)
			rules = append(rules, compiledRule{rule, pools[rule.TargetPoolID]})
		}
		slices.SortFunc(rules, func(a, b compiledRule) int { return cmp.Compare(a.Priority, b.Priority) })
		routes[policy.ID] = rules
	}
	return routes, nil
}

func (out *compiledConfig) compileListeners(ctx context.Context, listeners []domain.Listener, pools map[string]*compiledPool, routes map[string][]compiledRule, limits map[string]*domain.RateLimitPolicy, tlsPlans *tlsPlans) error {
	for i, l := range listeners {
		if err := ctx.Err(); err != nil {
			return err
		}
		listener := &out.Listeners[i]
		listener.Listener = l
		listener.Default = pools[l.DefaultPoolID]
		listener.Limit = lookup(limits, l.RateLimitPolicyID)
		if l.RoutingPolicyID != nil {
			listener.Routes = routes[*l.RoutingPolicyID]
		}
		if !l.IsEnabled {
			continue
		}
		if l.BindAddress == domain.BindDualStack {
			listener.Network = "tcp"
			listener.Endpoint = endpoint("", l.Port)
		} else {
			addr := netip.MustParseAddr(l.BindAddress).Unmap() // checked by config.Validate
			listener.Network = "tcp6"
			if addr.Is4() {
				listener.Network = "tcp4"
			}
			listener.Endpoint = endpoint(addr.String(), l.Port)
		}
		if l.TLSMode == domain.TLSTermination {
			server, err := tlsPlans.server(*l.TLSPolicyID)
			if err != nil {
				return fmt.Errorf("listener %q: %w", l.ID, err)
			}
			listener.TLS = server
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return nil
}
