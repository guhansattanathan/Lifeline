package compiler

import (
	"context"
	"fmt"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
)

func compilePools(ctx context.Context, out *plan.Configuration, cfg *config.Snapshot, tlsPlans *tlsPlans, limits map[string]*domain.RateLimitPolicy) (map[string]*plan.Pool, error) {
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
	pools := make(map[string]*plan.Pool, len(cfg.Pools))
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
		pool.Servers = make([]plan.Server, len(p.Servers))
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
