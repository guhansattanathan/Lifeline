package plan

import (
	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

type Rule struct {
	domain.RoutingRule
	Target *Pool
}
