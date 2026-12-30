package api

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

const (
	exportPath    = "/api/v1/config/export"
	importPath    = "/api/v1/config/import"
	formatVersion = 1
)

// A document uses the management API's public field names, durations and TLS
// versions. It excludes derived fields, key material and the audit history.
type section interface {
	exportItems(*config.Snapshot) []fields
	importItems(*config.Snapshot, json.RawMessage) error
}

func sections() map[string]section {
	listener := listenerResource()
	listener.enrich = nil // mode is derived from protocol
	health := healthCheckPolicyResource()
	health.enrich = func(p *domain.HealthCheckPolicy, f fields) {
		if p.ExpectedStatusCodes == nil {
			f["expected_status_codes"] = []uint16{}
		}
	}
	routing := routingPolicyResource()
	routing.decode = importRouting
	certificates := certificateResource(nil)
	certificates.enrich = nil
	certificates.decode = nil // Only public fields; resolve identities after decoding all policies.
	return map[string]section{
		"listeners":             listener,
		"health_check_policies": health,
		"rate_limit_policies":   rateLimitPolicyResource(),
		"affinity_policies":     affinityPolicyResource(),
		"routing_policies":      routing,
		"tls_policies":          tlsPolicyResource(),
		"certificates":          certificates,
		"backend_pools": resource[domain.BackendPool]{
			items: func(s *config.Snapshot) *[]domain.BackendPool { return &s.Pools },
			metadata: func(p *domain.BackendPool) (*string, *time.Time, *time.Time) {
				return &p.ID, &p.CreatedAt, &p.UpdatedAt
			},
			editable: poolFields,
			enrich:   func(p *domain.BackendPool, f fields) { f["servers"] = serverList(p) },
			decode:   importPool,
		},
	}
}

func (res resource[T]) exportItems(s *config.Snapshot) []fields {
	items := *res.items(s)
	out := make([]fields, 0, len(items))
	for i := range items {
		out = append(out, res.view(&items[i]))
	}
	return out
}

var portableID = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9_.-]{0,127}$`)

func take(in patch, name string, dst any) error {
	raw := in[name]
	if len(raw) == 0 || string(raw) == "null" || json.Unmarshal(raw, dst) != nil {
		return invalidField("missing or invalid %s", name)
	}
	delete(in, name)
	return nil
}

func takeID(in patch, id *string) error {
	if take(in, "id", id) != nil || !portableID.MatchString(*id) {
		return invalidField("invalid resource ID")
	}
	return nil
}

func requireFields(in patch, expected fields) error {
	for name := range expected {
		if in[name] == nil {
			return invalidField("missing %s", name)
		}
	}
	return nil
}

func (res resource[T]) importItems(s *config.Snapshot, raw json.RawMessage) error {
	var rows []patch
	if json.Unmarshal(raw, &rows) != nil || rows == nil {
		return invalidField("expected an array of objects")
	}
	var items []T
	for _, input := range rows {
		item := new(T)
		if err := requireFields(input, res.view(item)); err != nil {
			return err
		}
		id, created, updated := res.metadata(item)
		if err := takeID(input, id); err != nil {
			return err
		}
		if err := take(input, "created_at", created); err != nil {
			return err
		}
		if err := take(input, "updated_at", updated); err != nil {
			return err
		}
		if err := res.edit(item, input); err != nil {
			return err
		}
		items = append(items, *item)
	}
	*res.items(s) = items
	return nil
}

func exportConfiguration(s *config.Snapshot, _ *http.Request, _ patch) (any, error) {
	global := settingsFields(&s.Settings).view()
	global["updated_at"] = s.Settings.UpdatedAt
	out := fields{"version": formatVersion, "settings": global}
	for name, section := range sections() {
		out[name] = section.exportItems(s)
	}
	return out, nil
}

func importConfiguration(current *config.Snapshot, _ *http.Request, input patch) (any, error) {
	var version int
	if take(input, "version", &version) != nil || version != formatVersion {
		return nil, invalidField("unsupported configuration version")
	}
	var next config.Snapshot
	var global patch
	if err := take(input, "settings", &global); err != nil {
		return nil, err
	}
	f := settingsFields(&next.Settings)
	f["updated_at"] = &next.Settings.UpdatedAt
	if err := requireFields(global, f); err != nil {
		return nil, err
	}
	if err := f.apply(global); err != nil {
		return nil, err
	}
	for name, section := range sections() {
		if err := section.importItems(&next, input[name]); err != nil {
			return nil, invalidField("%s: %s", name, err)
		}
		delete(input, name)
	}
	if len(input) != 0 {
		return nil, invalidField("unknown configuration section")
	}
	if err := restoreCertificates(&next, current.Certificates); err != nil {
		return nil, err
	}
	// Manager.Update validates the entire graph before preparing and committing.
	*current = next
	return fields{"imported": true, "version": formatVersion}, nil
}

func importPool(p *domain.BackendPool, input patch) error {
	var rows []patch
	if err := take(input, "servers", &rows); err != nil {
		return err
	}
	updated := p.UpdatedAt
	if err := editPool(p, input); err != nil {
		return err
	}
	p.UpdatedAt = updated
	for _, row := range rows {
		var b domain.BackendServer
		if err := takeID(row, &b.ID); err != nil {
			return err
		}
		if err := take(row, "pool_id", &b.PoolID); err != nil {
			return err
		}
		if err := take(row, "created_at", &b.CreatedAt); err != nil {
			return err
		}
		if err := take(row, "updated_at", &updated); err != nil {
			return err
		}
		if err := requireFields(row, serverFields(&b)); err != nil {
			return err
		}
		if err := editServer(&b, row); err != nil {
			return err
		}
		b.UpdatedAt = updated
		p.Servers = append(p.Servers, b)
	}
	return nil
}

func importRouting(p *domain.RoutingPolicy, input patch) error {
	var rows []patch
	if err := take(input, "rules", &rows); err != nil {
		return err
	}
	if err := routingPolicyResource().editable(p).apply(input); err != nil {
		return err
	}
	for _, row := range rows {
		var rule domain.RoutingRule
		if err := takeID(row, &rule.ID); err != nil {
			return err
		}
		if err := take(row, "policy_id", &rule.PolicyID); err != nil {
			return err
		}
		f := ruleFields(&rule)
		if err := requireFields(row, f); err != nil {
			return err
		}
		if err := f.apply(row); err != nil {
			return err
		}
		if strings.ContainsAny(rule.Path, "?#") || (rule.PathMatchType != domain.PathExact && rule.PathMatchType != domain.PathPrefix) {
			return invalidField("invalid route path or match type")
		}
		p.Rules = append(p.Rules, rule)
	}
	return nil
}

// Ciphertext is bound to the local certificate ID. Prefer the same ID and
// chain, or resolve a unique pre-provisioned copy on another installation.
func restoreCertificates(next *config.Snapshot, existing []domain.Certificate) error {
	local := map[string]domain.Certificate{}
	byChain := map[string][]string{}
	for _, c := range existing {
		local[c.ID] = c
		if c.PrivateKeyRef != "" {
			byChain[c.CertificatePEM] = append(byChain[c.CertificatePEM], c.ID)
		}
	}
	ids := map[string]string{}
	for i := range next.Certificates {
		c := &next.Certificates[i]
		sourceID := c.ID
		if _, exists := ids[sourceID]; exists {
			return invalidField("duplicate certificate ID")
		}
		old, found := local[sourceID]
		if !found || old.CertificatePEM != c.CertificatePEM {
			matches := byChain[c.CertificatePEM]
			if len(matches) > 1 {
				return invalidField("ambiguous local identity for certificate %s", sourceID)
			}
			if len(matches) == 1 {
				old = local[matches[0]]
				c.ID = old.ID
			}
		}
		if old.CertificatePEM == c.CertificatePEM {
			c.PrivateKeyRef, c.SealedKey = old.PrivateKeyRef, old.SealedKey
		}
		if err := editCertificate(c, nil, nil); err != nil {
			return invalidField("invalid public chain or missing matching local server identity")
		}
		ids[sourceID] = c.ID
	}
	for _, policy := range next.TLSPolicies {
		for _, refs := range [][]string{policy.CertificateIDs, policy.TrustedCAIDs} {
			for i, id := range refs {
				if _, ok := ids[id]; !ok {
					return invalidField("unknown certificate in TLS policy")
				}
				refs[i] = ids[id]
			}
		}
	}
	return nil
}
