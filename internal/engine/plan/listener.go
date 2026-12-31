package plan

import (
	"crypto/tls"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

type Listener struct {
	domain.Listener
	Network, Endpoint string
	Default           *Pool
	Routes            []Rule
	Limit             *domain.RateLimitPolicy
	TLS               *tls.Config
}
