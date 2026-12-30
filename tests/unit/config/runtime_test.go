package config_test

import (
	"context"
	"errors"
	"testing"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

// Until the engine exists, model publication with the instance name alone.
type testRuntime struct {
	prepareErr         error
	prepares, discards int
	active             string
	staged             int
}

type testPreparedConfig struct {
	runtime *testRuntime
	name    string
}

var _ config.Runtime = (*testRuntime)(nil)
var _ config.PreparedConfig = (*testPreparedConfig)(nil)

func (r *testRuntime) Prepare(ctx context.Context, cfg *config.Snapshot) (config.PreparedConfig, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.prepares++
	if r.prepareErr != nil {
		return nil, r.prepareErr
	}
	r.staged++
	return &testPreparedConfig{runtime: r, name: cfg.Settings.InstanceName}, nil
}

func (p *testPreparedConfig) Activate() {
	p.runtime.active = p.name
	p.runtime.staged--
}

func (p *testPreparedConfig) Discard() {
	p.runtime.discards++
	p.runtime.staged--
}

func TestRuntimeContract(t *testing.T) {
	r := &testRuntime{active: "original"}
	checkRuntimeContract(t, r, func() string { return r.active })
	if r.staged != 0 {
		t.Fatalf("%d configurations still staged", r.staged)
	}
}

// A runtime implementation can reuse this check by exposing its active instance name.
func checkRuntimeContract(t *testing.T, r config.Runtime, activeName func() string) {
	t.Helper()
	initial := activeName()
	cfg := config.Snapshot{Settings: domain.NewGlobalSettings()}
	cfg.Settings.InstanceName = initial + "-updated"

	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if p, err := r.Prepare(cancelled, &cfg); p != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled Prepare returned (%v, %v), want (nil, context.Canceled)", p, err)
	}
	if activeName() != initial {
		t.Fatal("cancelled preparation changed active configuration")
	}

	prepare := func() config.PreparedConfig {
		t.Helper()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		p, err := r.Prepare(ctx, &cfg)
		if err != nil || p == nil {
			t.Fatalf("Prepare returned (%v, %v)", p, err)
		}
		if activeName() != initial {
			p.Discard()
			t.Fatal("Prepare published configuration before activation")
		}
		return p
	}

	prepare().Discard()
	if activeName() != initial {
		t.Fatal("Discard changed active configuration")
	}
	prepare().Activate()
	if got := activeName(); got != cfg.Settings.InstanceName {
		t.Fatalf("active instance = %q, want %q", got, cfg.Settings.InstanceName)
	}
}
