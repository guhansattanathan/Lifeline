// Package compiler resolves configuration references without opening sockets.
package compiler

import (
	"context"
	"net"
	"strconv"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/control/keystore"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
)

type Compiler struct{ keys *keystore.Keys }

func New(keys *keystore.Keys) *Compiler { return &Compiler{keys: keys} }

func endpoint(host string, port uint16) string {
	return net.JoinHostPort(host, strconv.Itoa(int(port)))
}

func lookup[T any](index map[string]*T, id *string) *T {
	if id == nil {
		return nil
	}
	return index[*id]
}

// Compile resolves a private copy of the snapshot into a read-only plan.
// Only explicit attachments are effective. Global defaults apply at creation.
func (r *Compiler) Compile(ctx context.Context, src *config.Snapshot) (*plan.Configuration, error) {
	// Prepare can also be called directly, outside the control manager.
	if err := config.Validate(src); err != nil {
		return nil, err
	}
	cfg := src.Clone()
	out := &plan.Configuration{Settings: cfg.Settings, Pools: make([]plan.Pool, len(cfg.Pools)), Listeners: make([]plan.Listener, len(cfg.Listeners))}
	tlsPlans := newTLSPlans(cfg, r.keys)
	limits := make(map[string]*domain.RateLimitPolicy)
	for i := range cfg.RateLimitPolicies {
		v := &cfg.RateLimitPolicies[i]
		if v.IsEnabled {
			limits[v.ID] = v
		}
	}
	pools, err := compilePools(ctx, out, cfg, tlsPlans, limits)
	if err != nil {
		return nil, err
	}
	routes, err := compileRoutes(ctx, cfg.RoutingPolicies, pools)
	if err != nil {
		return nil, err
	}
	if err := compileListeners(ctx, out, cfg.Listeners, pools, routes, limits, tlsPlans); err != nil {
		return nil, err
	}
	return out, nil
}
