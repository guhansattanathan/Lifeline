package compiler

import (
	"context"
	"fmt"
	"net/netip"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
)

func compileListeners(ctx context.Context, out *plan.Configuration, listeners []domain.Listener, pools map[string]*plan.Pool, routes map[string][]plan.Rule, limits map[string]*domain.RateLimitPolicy, tlsPlans *tlsPlans) error {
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
