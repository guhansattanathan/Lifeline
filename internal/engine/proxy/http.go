package proxy

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine/balancer"
	"github.com/guhansattanathan/LifelineLB/internal/engine/connection"
	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
	"github.com/guhansattanathan/LifelineLB/internal/engine/routing"
)

type httpHandler struct {
	listener    *plan.Listener
	connections *connection.Manager
	counters    *Counters
}

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func (h *httpHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.counters.Requests.Add(1)
	if r.Method == http.MethodConnect {
		http.Error(w, "CONNECT is not supported", http.StatusMethodNotAllowed)
		return
	}
	target := routing.Match(h.listener, r)
	client, _ := netip.ParseAddrPort(r.RemoteAddr)
	reverse := httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			// ReverseProxy has stripped hop-by-hop headers and untrusted forwarding chains.
			pr.SetXForwarded()
		},
		Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
			reservation, err := h.connections.Reserve(target.ID, domain.ProtocolHTTP, client.Addr().Unmap())
			if err != nil {
				if req.Body != nil {
					req.Body.Close()
				}
				return nil, err
			}
			return reservation.RoundTrip(req)
		}),
		ErrorHandler: h.upstreamError,
	}
	reverse.ServeHTTP(w, r)
}

func (h *httpHandler) upstreamError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	h.counters.Errors.Add(1)
	status := http.StatusBadGateway
	var network net.Error
	switch {
	case errors.Is(err, balancer.ErrNoBackend):
		status = http.StatusServiceUnavailable
	case errors.Is(err, context.DeadlineExceeded) || errors.As(err, &network) && network.Timeout():
		status = http.StatusGatewayTimeout
	}
	http.Error(w, http.StatusText(status), status)
}
