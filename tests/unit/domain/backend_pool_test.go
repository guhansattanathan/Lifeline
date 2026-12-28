package domain_test

import (
	"github.com/guhansattanathan/LifelineLB/internal/domain"

	"testing"
	"time"
)

func TestNewBackendPool(t *testing.T) {
	p := domain.NewBackendPool()
	if !p.IsEnabled || p.TLSEnabled || p.Algorithm != domain.AlgorithmRoundRobin ||
		p.ConnectTimeout != 5*time.Second || p.ResponseTimeout != 30*time.Second ||
		p.MaxConnections != 0 || len(p.Servers) != 0 {
		t.Fatalf("unexpected defaults: %+v", p)
	}
}

func TestBackendPoolCompatibleWith(t *testing.T) {
	for _, tc := range []struct {
		listener, pool    domain.Protocol
		mode              domain.TLSMode
		upstreamTLS, want bool
	}{
		{domain.ProtocolHTTP, domain.ProtocolHTTP, domain.TLSTermination, false, true},
		{domain.ProtocolHTTP, domain.ProtocolHTTP, domain.TLSTermination, true, true},
		{domain.ProtocolHTTP, domain.ProtocolHTTP, domain.TLSDisabled, true, true},
		{domain.ProtocolTCP, domain.ProtocolTCP, domain.TLSPassthrough, false, true},
		{domain.ProtocolTCP, domain.ProtocolTCP, domain.TLSPassthrough, true, false},
		{domain.ProtocolHTTP, domain.ProtocolHTTP, domain.TLSPassthrough, false, false},
		{domain.ProtocolHTTP, domain.ProtocolTCP, domain.TLSDisabled, false, false},
		{domain.ProtocolTCP, domain.ProtocolHTTP, domain.TLSDisabled, false, false},
		{"", "", domain.TLSDisabled, false, false},
	} {
		p := domain.BackendPool{Protocol: tc.pool, TLSEnabled: tc.upstreamTLS}
		l := domain.Listener{Protocol: tc.listener, TLSMode: tc.mode}
		if got := p.CompatibleWith(l); got != tc.want {
			t.Errorf("%+v: got %t", tc, got)
		}
	}
}
