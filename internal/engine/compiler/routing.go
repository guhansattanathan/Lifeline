package compiler

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
)

func compileRoutes(ctx context.Context, policies []domain.RoutingPolicy, pools map[string]*plan.Pool) (map[string][]plan.Rule, error) {
	routes := make(map[string][]plan.Rule)
	for _, policy := range policies {
		if !policy.IsEnabled {
			continue
		}
		var rules []plan.Rule
		for _, rule := range policy.Rules {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if !rule.IsEnabled {
				continue
			}
			headers := make(map[string]string, len(rule.Headers))
			for name, value := range rule.Headers {
				headers[strings.ToLower(name)] = value
			}
			rule.Headers = headers
			rule.Host = strings.ToLower(rule.Host)
			rules = append(rules, plan.Rule{RoutingRule: rule, Target: pools[rule.TargetPoolID]})
		}
		slices.SortFunc(rules, func(a, b plan.Rule) int { return cmp.Compare(a.Priority, b.Priority) })
		routes[policy.ID] = rules
	}
	return routes, nil
}
