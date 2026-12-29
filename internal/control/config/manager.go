package config

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
)

// ErrNotLoaded indicates that no configuration has been loaded successfully.
var ErrNotLoaded = errors.New("configuration not loaded")

// Manager keeps the last successfully loaded configuration available to readers.
type Manager struct {
	store   Store
	loadMu  sync.Mutex
	current atomic.Pointer[Snapshot] // Immutable once published.
}

// NewManager creates an unloaded manager. The caller owns the store.
func NewManager(store Store) *Manager {
	return &Manager{store: store}
}

// Load serializes reads from the store while keeping the previous snapshot
// available until a new load succeeds.
func (m *Manager) Load(ctx context.Context) error {
	m.loadMu.Lock()
	defer m.loadMu.Unlock()

	cfg, err := m.store.Load(ctx)
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}
	if err := Validate(&cfg); err != nil {
		return fmt.Errorf("validate loaded configuration: %w", err)
	}
	m.current.Store(&cfg)
	return nil
}

// Snapshot returns an independent copy of the current configuration.
func (m *Manager) Snapshot() (Snapshot, error) {
	cfg := m.current.Load()
	if cfg == nil {
		return Snapshot{}, ErrNotLoaded
	}
	return *cfg.Clone(), nil
}
