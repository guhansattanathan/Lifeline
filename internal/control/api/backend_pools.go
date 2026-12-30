package api

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func poolFields(p *domain.BackendPool) fields {
	return fields{
		"name":                   &p.Name,
		"description":            &p.Description,
		"protocol":               &p.Protocol,
		"algorithm":              &p.Algorithm,
		"health_check_policy_id": &p.HealthCheckPolicyID,
		"affinity_policy_id":     &p.AffinityPolicyID,
		"rate_limit_policy_id":   &p.RateLimitPolicyID,
		"tls_enabled":            &p.TLSEnabled,
		"tls_policy_id":          &p.TLSPolicyID,
		"connect_timeout":        &p.ConnectTimeout,
		"response_timeout":       &p.ResponseTimeout,
		"max_connections":        &p.MaxConnections,
		"is_enabled":             &p.IsEnabled,
	}
}

func poolView(p *domain.BackendPool) fields {
	f := poolFields(p).view()
	f["id"], f["created_at"], f["updated_at"] = p.ID, p.CreatedAt, p.UpdatedAt
	f["servers"] = serverList(p)
	return f
}

func editPool(p *domain.BackendPool, input patch) error {
	if err := poolFields(p).apply(input); err != nil {
		return err
	}
	if strings.TrimSpace(p.Name) == "" {
		return invalidField("pool name is required")
	}
	if p.Protocol != domain.ProtocolHTTP && p.Protocol != domain.ProtocolTCP {
		return invalidField("protocol must be http or tcp")
	}
	switch p.Algorithm {
	case domain.AlgorithmRoundRobin, domain.AlgorithmWeightedRoundRobin, domain.AlgorithmLeastConnections, domain.AlgorithmLeastResponseTime, domain.AlgorithmIPHash:
	default:
		return invalidField("unsupported algorithm")
	}
	if !p.TLSEnabled && input["tls_policy_id"] == nil {
		p.TLSPolicyID = nil
	}
	p.UpdatedAt = time.Now().UTC()
	return nil
}

func pools(s *config.Snapshot, r *http.Request, input patch) (any, error) {
	if r.Method == "POST" {
		p := s.Settings.NewBackendPool(string(input["tls_enabled"]) == "true")
		if err := editPool(&p, input); err != nil {
			return nil, err
		}
		p.ID, p.CreatedAt = uuid.NewString(), p.UpdatedAt
		s.Pools = append(s.Pools, p)
		return poolView(&p), nil
	}
	list := make([]fields, 0, len(s.Pools))
	for i := range s.Pools {
		list = append(list, poolView(&s.Pools[i]))
	}
	return list, nil
}

func poolIndex(s *config.Snapshot, r *http.Request) int {
	id := r.PathValue("pool")
	return slices.IndexFunc(s.Pools, func(p domain.BackendPool) bool { return p.ID == id })
}

func pool(s *config.Snapshot, r *http.Request, input patch) (any, error) {
	i := poolIndex(s, r)
	if i < 0 {
		return nil, errMissing
	}
	p := &s.Pools[i]
	switch r.Method {
	case "DELETE":
		s.Pools = slices.Delete(s.Pools, i, i+1)
		return nil, nil
	case "PATCH":
		if err := editPool(p, input); err != nil {
			return nil, err
		}
	}
	return poolView(p), nil
}
