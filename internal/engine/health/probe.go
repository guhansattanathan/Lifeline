package health

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"slices"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
)

// Probes bypass balancing and capacity reservations so unavailable members
// and standby servers remain observable. The timeout covers the whole check.
func probe(parent context.Context, p *plan.Pool, v *plan.Server) bool {
	check := p.Check
	ctx, cancel := context.WithTimeout(parent, check.Timeout)
	defer cancel()
	if ctx.Err() != nil {
		return false
	}
	d := &net.Dialer{}
	if check.Protocol == domain.ProtocolTCP {
		dial := d.DialContext
		if check.TLSEnabled {
			dial = (&tls.Dialer{NetDialer: d, Config: p.ProbeTLS}).DialContext
		}
		conn, err := dial(ctx, "tcp", v.ProbeEndpoint)
		if err != nil {
			return false
		}
		conn.Close()
		return true
	}
	scheme := "http"
	if check.TLSEnabled {
		scheme = "https"
	}
	req, err := http.NewRequestWithContext(ctx, check.Method, scheme+"://"+v.ProbeEndpoint+check.Path, nil)
	if err != nil {
		return false
	}
	// RoundTrip observes the actual endpoint status without following redirects.
	// Bind dialing to the probe lifetime, including cancellation during reload.
	tr := &http.Transport{
		DisableKeepAlives:  true,
		DisableCompression: true,
		TLSClientConfig:    p.ProbeTLS,
		DialContext: func(_ context.Context, network, address string) (net.Conn, error) {
			return d.DialContext(ctx, network, address)
		},
	}
	defer tr.CloseIdleConnections()
	resp, err := tr.RoundTrip(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return slices.Contains(check.ExpectedStatusCodes, uint16(resp.StatusCode))
}
