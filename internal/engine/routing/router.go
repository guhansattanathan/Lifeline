// Package routing evaluates HTTP conditions in compiled priority order.
package routing

import (
	"net"
	"net/http"
	"slices"
	"strings"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
)

// Match returns the first matching pool. An unavailable target must not
// silently route traffic to a different service.
func Match(l *plan.Listener, r *http.Request) *plan.Pool {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	for _, rule := range l.Routes {
		if rule.Host != "" && !strings.EqualFold(rule.Host, host) && !strings.EqualFold(rule.Host, r.Host) {
			continue
		}
		if rule.Method != "" && rule.Method != r.Method {
			continue
		}
		if rule.Path != "" {
			if rule.PathMatchType == domain.PathPrefix {
				if !strings.HasPrefix(r.URL.Path, rule.Path) {
					continue
				}
			} else if r.URL.Path != rule.Path {
				continue
			}
		}
		if matchesHeaders(rule.Headers, r) {
			return rule.Target
		}
	}
	return l.Default
}

func matchesHeaders(headers map[string]string, r *http.Request) bool {
	for name, value := range headers {
		if name == "host" {
			if !strings.EqualFold(r.Host, value) {
				return false
			}
		} else if !slices.Contains(r.Header.Values(name), value) {
			return false
		}
	}
	return true
}
