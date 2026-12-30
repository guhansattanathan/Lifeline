package config_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/control/store/sqlite"
	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

func TestManagerLoadSQLite(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "lifeline.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})

	ctx := t.Context()
	m := config.NewManager(db)
	if _, err := m.Snapshot(); !errors.Is(err, config.ErrNotLoaded) {
		t.Fatalf("before Load got %v, want ErrNotLoaded", err)
	}
	if err := m.Load(ctx); err != nil {
		t.Fatal(err)
	}
	initial, err := m.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(initial.Settings, domain.NewGlobalSettings()) {
		t.Fatal("expected the database defaults")
	}

	want := initial.Settings.DefaultConnectTimeout + time.Second
	if err := db.Update(ctx, func(s *config.Snapshot) error {
		s.Settings.DefaultConnectTimeout = want
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	before, err := m.Snapshot()
	if err != nil || !reflect.DeepEqual(before, initial) {
		t.Fatalf("snapshot changed before reload, err = %v", err)
	}
	if err := m.Load(ctx); err != nil {
		t.Fatal(err)
	}
	after, err := m.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if got := after.Settings.DefaultConnectTimeout; got != want {
		t.Fatalf("after reload got timeout %v, want %v", got, want)
	}
}

type loadFunc func(context.Context) (config.Snapshot, error)

func (f loadFunc) Load(ctx context.Context) (config.Snapshot, error) {
	return f(ctx)
}

func (loadFunc) Update(context.Context, func(*config.Snapshot) error) error {
	panic("manager load must not write to the store")
}

func TestManagerFailedLoadAndSnapshotIsolation(t *testing.T) {
	m := config.NewManager(loadFunc(func(ctx context.Context) (config.Snapshot, error) {
		if err := ctx.Err(); err != nil {
			return config.Snapshot{}, err
		}
		return config.Snapshot{
			Settings: domain.NewGlobalSettings(),
			Pools:    []domain.BackendPool{{ID: "pool", Protocol: domain.ProtocolTCP, Servers: []domain.BackendServer{{ID: "server", PoolID: "pool", Address: "original"}}}},
		}, nil
	}))
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if err := m.Load(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatalf("first load got %v, want context.Canceled", err)
	}
	if _, err := m.Snapshot(); !errors.Is(err, config.ErrNotLoaded) {
		t.Fatalf("after failed load got %v, want ErrNotLoaded", err)
	}
	if err := m.Load(t.Context()); err != nil {
		t.Fatal(err)
	}
	s, err := m.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	s.Pools[0].Servers[0].Address = "edited"
	if err := m.Load(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatalf("reload got %v, want context.Canceled", err)
	}
	current, err := m.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if got := current.Pools[0].Servers[0].Address; got != "original" {
		t.Fatalf("stored address changed to %q", got)
	}
}

func TestManagerSnapshotDuringReload(t *testing.T) {
	started := make(chan struct{})
	resume := make(chan struct{})
	first := true
	m := config.NewManager(loadFunc(func(ctx context.Context) (config.Snapshot, error) {
		if first {
			first = false
			return config.Snapshot{Settings: domain.NewGlobalSettings()}, nil
		}
		close(started)
		select {
		case <-resume:
			settings := domain.NewGlobalSettings()
			settings.InstanceName = "reloaded"
			return config.Snapshot{Settings: settings}, nil
		case <-ctx.Done():
			return config.Snapshot{}, ctx.Err()
		}
	}))
	if err := m.Load(t.Context()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- m.Load(ctx) }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("reload did not start")
	}
	s, err := m.Snapshot()
	close(resume)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err != nil || !reflect.DeepEqual(s.Settings, domain.NewGlobalSettings()) {
		t.Fatalf("previous configuration unavailable during reload, err = %v", err)
	}
}
