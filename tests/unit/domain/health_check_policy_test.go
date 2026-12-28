package domain_test

import (
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func TestHealthCheckDefaults(t *testing.T) {
	p := domain.NewHealthCheckPolicy(domain.ProtocolHTTP)
	p.Name = "Web"
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	if !p.IsEnabled || !p.ActiveEnabled || !p.PassiveEnabled || p.TLSEnabled ||
		p.Interval != 5*time.Second || p.Timeout != 2*time.Second ||
		p.HealthyThreshold != 2 || p.UnhealthyThreshold != 3 ||
		p.Path != "/health" || p.Method != "GET" ||
		len(p.ExpectedStatusCodes) != 1 || p.ExpectedStatusCodes[0] != 200 {
		t.Fatalf("unexpected defaults: %+v", p)
	}
}

func TestIndependentHealthProbe(t *testing.T) {
	p := domain.NewHealthCheckPolicy(domain.ProtocolHTTP)
	p.Name, p.TLSEnabled = "Database readiness", true
	s := domain.BackendServer{Port: 5432}
	if p.ProbePort(s) != 5432 {
		t.Fatal("expected member port")
	}
	port := uint16(9090)
	p.Port = &port
	if p.ProbePort(s) != 9090 {
		t.Fatal("expected override")
	}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestHealthCheckValidation(t *testing.T) {
	p := domain.NewHealthCheckPolicy(domain.ProtocolTCP)
	p.Name = "TCP"
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	p.Protocol = domain.ProtocolHTTP
	if p.Validate() == nil {
		t.Fatal("accepted missing HTTP settings")
	}
	p.ActiveEnabled = false
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*domain.HealthCheckPolicy){
		"name":      func(p *domain.HealthCheckPolicy) { p.Name = " " },
		"protocol":  func(p *domain.HealthCheckPolicy) { p.Protocol = "udp" },
		"timeout":   func(p *domain.HealthCheckPolicy) { p.Timeout = 0 },
		"interval":  func(p *domain.HealthCheckPolicy) { p.Interval = -1 },
		"port":      func(p *domain.HealthCheckPolicy) { p.Port = new(uint16) },
		"threshold": func(p *domain.HealthCheckPolicy) { p.HealthyThreshold = 0 },
		"path":      func(p *domain.HealthCheckPolicy) { p.Path = "health" },
		"method":    func(p *domain.HealthCheckPolicy) { p.Method = "bad method" },
		"codes":     func(p *domain.HealthCheckPolicy) { p.ExpectedStatusCodes = nil },
		"status":    func(p *domain.HealthCheckPolicy) { p.ExpectedStatusCodes = []uint16{200, 600} },
	} {
		t.Run(name, func(t *testing.T) {
			p := domain.NewHealthCheckPolicy(domain.ProtocolHTTP)
			p.Name = "Web"
			change(&p)
			if p.Validate() == nil {
				t.Fatal("accepted invalid settings")
			}
		})
	}
}
