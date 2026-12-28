package domain_test

import (
	"testing"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func TestRoutingReference(t *testing.T) {
	id := "web"
	l := domain.Listener{Protocol: domain.ProtocolTCP}
	if l.ValidateRouting() != nil {
		t.Fatal("TCP without a policy should be valid")
	}
	l.RoutingPolicyID = &id
	if l.ValidateRouting() == nil {
		t.Fatal("TCP accepted HTTP routing")
	}
	l.Protocol = domain.ProtocolHTTP
	if err := l.ValidateRouting(); err != nil {
		t.Fatal(err)
	}
}

func TestRoutingPolicy(t *testing.T) {
	p := domain.NewRoutingPolicy()
	p.ID, p.Name = "web", "Web"
	r := domain.NewRoutingRule(p.ID)
	r.ID, r.Name, r.TargetPoolID = "v2", "Version two", "api"
	p.Rules = []domain.RoutingRule{r}
	if p.Validate() == nil {
		t.Fatal("accepted empty conditions")
	}
	r.Host, r.Method, r.Path = "example.com", "GET", "/api"
	r.Headers["X-Version"] = "2"
	p.Rules[0] = r
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	r.ID = "other"
	p.Rules = append(p.Rules, r)
	if p.Validate() == nil {
		t.Fatal("accepted duplicate priority")
	}
	p.Rules[1].Priority = 1
	p.Rules[1].PolicyID = "different"
	if p.Validate() == nil {
		t.Fatal("accepted another policy's rule")
	}
}
