package api

import (
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func serverFields(b *domain.BackendServer) fields {
	return fields{
		"name":                 &b.Name,
		"description":          &b.Description,
		"address":              &b.Address,
		"port":                 &b.Port,
		"weight":               &b.Weight,
		"rate_limit_policy_id": &b.RateLimitPolicyID,
		"max_connections":      &b.MaxConnections,
		"is_enabled":           &b.IsEnabled,
		"is_backup":            &b.IsBackup,
	}
}

func serverView(b *domain.BackendServer) fields {
	f := serverFields(b)
	f["id"], f["pool_id"] = b.ID, b.PoolID
	f["created_at"], f["updated_at"] = b.CreatedAt, b.UpdatedAt
	return f
}

func serverList(p *domain.BackendPool) []fields {
	list := make([]fields, 0, len(p.Servers))
	for i := range p.Servers {
		list = append(list, serverView(&p.Servers[i]))
	}
	return list
}

var hostLabel = regexp.MustCompile("^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$")

func validAddress(address string) bool {
	if ip, err := netip.ParseAddr(address); err == nil {
		return ip.Zone() == ""
	}
	host := strings.TrimSuffix(address, ".")
	if len(host) > 253 || strings.Trim(host, "0123456789.") == "" {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if !hostLabel.MatchString(label) {
			return false
		}
	}
	return true
}

func editServer(b *domain.BackendServer, input patch) error {
	if err := serverFields(b).apply(input); err != nil {
		return err
	}
	if strings.TrimSpace(b.Name) == "" {
		return invalidField("server name is required")
	}
	if !validAddress(b.Address) {
		return invalidField("expected an IP address or hostname without a port")
	}
	if b.Port == 0 || b.Weight == 0 {
		return invalidField("port and weight must be positive")
	}
	b.UpdatedAt = time.Now().UTC()
	return nil
}

func servers(s *config.Snapshot, r *http.Request, input patch) (any, error) {
	i := poolIndex(s, r)
	if i < 0 {
		return nil, errMissing
	}
	p := &s.Pools[i]
	if r.Method != "POST" {
		return serverList(p), nil
	}
	b := s.Settings.NewBackendServer(p.ID)
	if err := editServer(&b, input); err != nil {
		return nil, err
	}
	b.ID, b.CreatedAt = uuid.NewString(), b.UpdatedAt
	p.Servers = append(p.Servers, b)
	p.UpdatedAt = b.UpdatedAt
	return serverView(&b), nil
}

func server(s *config.Snapshot, r *http.Request, input patch) (any, error) {
	i := poolIndex(s, r)
	if i < 0 {
		return nil, errMissing
	}
	p := &s.Pools[i]
	id := r.PathValue("server")
	j := slices.IndexFunc(p.Servers, func(b domain.BackendServer) bool { return b.ID == id })
	if j < 0 {
		return nil, errMissing
	}
	b := &p.Servers[j]
	switch r.Method {
	case "DELETE":
		p.Servers = slices.Delete(p.Servers, j, j+1)
		p.UpdatedAt = time.Now().UTC()
		return nil, nil
	case "PATCH":
		if err := editServer(b, input); err != nil {
			return nil, err
		}
		p.UpdatedAt = b.UpdatedAt
	}
	return serverView(b), nil
}
