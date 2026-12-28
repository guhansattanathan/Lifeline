package config_test

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/control/store/sqlite"
)

func TestSQLiteStoreContract(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "lifeline.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	checkStoreContract(t, db)
}

func checkStoreContract(t *testing.T, store config.Store) {
	t.Helper()
	ctx := t.Context()
	load := func() config.Snapshot {
		t.Helper()
		s, err := store.Load(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}

	s := load()
	initial := s.Settings.DefaultConnectTimeout
	s.Settings.DefaultConnectTimeout += time.Second
	if got := load().Settings.DefaultConnectTimeout; got != initial {
		t.Fatalf("editing a loaded snapshot changed stored timeout from %v to %v", initial, got)
	}

	want := initial + 2*time.Second
	if err := store.Update(ctx, func(s *config.Snapshot) error {
		s.Settings.DefaultConnectTimeout = want
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := load().Settings.DefaultConnectTimeout; got != want {
		t.Fatalf("after commit got timeout %v, want %v", got, want)
	}

	rejected := errors.New("reject edit")
	err := store.Update(ctx, func(s *config.Snapshot) error {
		if got := s.Settings.DefaultConnectTimeout; got != want {
			t.Errorf("edit received timeout %v, want latest value %v", got, want)
		}
		s.Settings.DefaultConnectTimeout = initial
		return rejected
	})
	if !errors.Is(err, rejected) {
		t.Fatalf("Update returned %v, want %v", err, rejected)
	}
	if got := load().Settings.DefaultConnectTimeout; got != want {
		t.Fatalf("after rollback got timeout %v, want %v", got, want)
	}
}
