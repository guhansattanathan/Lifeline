package plan

import (
	"crypto/tls"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

type Pool struct {
	domain.BackendPool
	Servers         []Server
	Primary, Backup []*Server
	Check           *domain.HealthCheckPolicy
	ProbeTLS, TLS   *tls.Config
	Affinity        *domain.AffinityPolicy
	Limit           *domain.RateLimitPolicy
}

type Server struct {
	domain.BackendServer
	Endpoint, ProbeEndpoint string
	Limit                   *domain.RateLimitPolicy
}
