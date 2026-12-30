package api

import (
	"cmp"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func ruleFields(rule *domain.RoutingRule) fields {
	return fields{
		"name":            &rule.Name,
		"priority":        &rule.Priority,
		"host":            &rule.Host,
		"path":            &rule.Path,
		"path_match_type": &rule.PathMatchType,
		"method":          &rule.Method,
		"headers":         &rule.Headers,
		"target_pool_id":  &rule.TargetPoolID,
		"is_enabled":      &rule.IsEnabled,
	}
}

func ruleView(rule *domain.RoutingRule) fields {
	f := ruleFields(rule)
	f["id"], f["policy_id"] = rule.ID, rule.PolicyID
	return f
}

func ruleList(p *domain.RoutingPolicy) []fields {
	rules := slices.Clone(p.Rules)
	slices.SortFunc(rules, func(a, b domain.RoutingRule) int { return cmp.Compare(a.Priority, b.Priority) })
	result := make([]fields, 0, len(rules))
	for i := range rules {
		result = append(result, ruleView(&rules[i]))
	}
	return result
}

func routingRules(s *config.Snapshot, r *http.Request, input patch) (any, error) {
	id := r.PathValue("policy")
	i := slices.IndexFunc(s.RoutingPolicies, func(p domain.RoutingPolicy) bool { return p.ID == id })
	if i < 0 {
		return nil, errMissing
	}
	p := &s.RoutingPolicies[i]
	ruleID := r.PathValue("rule")
	if r.Method == "POST" {
		rule := domain.NewRoutingRule(id)
		rule.ID = uuid.NewString()
		ruleID = rule.ID
		p.Rules = append(p.Rules, rule)
	} else if ruleID == "" {
		return ruleList(p), nil
	}

	j := slices.IndexFunc(p.Rules, func(rule domain.RoutingRule) bool { return rule.ID == ruleID })
	if j < 0 {
		return nil, errMissing
	}
	rule := &p.Rules[j]
	switch r.Method {
	case "DELETE":
		p.Rules = slices.Delete(p.Rules, j, j+1)
		p.UpdatedAt = time.Now().UTC()
		return nil, nil
	case "POST", "PATCH":
		// JSON decoding into an existing map would silently retain removed conditions.
		if input["headers"] != nil {
			rule.Headers = nil
		}
		if err := ruleFields(rule).apply(input); err != nil {
			return nil, err
		}
		if strings.ContainsAny(rule.Path, "?#") {
			return nil, invalidField("path must exclude query strings and fragments")
		}
		if rule.PathMatchType != domain.PathExact && rule.PathMatchType != domain.PathPrefix {
			return nil, invalidField("path_match_type must be exact or prefix")
		}
		p.UpdatedAt = time.Now().UTC()
	}
	return ruleView(rule), nil
}
