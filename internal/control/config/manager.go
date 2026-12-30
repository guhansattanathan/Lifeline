package config

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/guhansattanathan/LifelineLB/internal/control/monitor"
)

// ErrNotLoaded indicates that no configuration has been loaded successfully.
var ErrNotLoaded = errors.New("configuration not loaded")

// Manager serializes configuration changes while readers access the last publication.
type Manager struct {
	store   Store
	runtime Runtime
	writeMu sync.Mutex
	current atomic.Pointer[Snapshot] // Immutable once published.
}

// NewManager creates an unloaded manager. The caller owns the store.
func NewManager(store Store) *Manager {
	return NewManagerWithRuntime(store, nil)
}

// NewManagerWithRuntime stages loads and updates for the supplied runtime.
// A nil runtime enables configuration-only use. The caller owns both dependencies.
func NewManagerWithRuntime(store Store, runtime Runtime) *Manager {
	return &Manager{store: store, runtime: runtime}
}

// Monitoring exposes only the read side of the runtime that receives updates.
// Configuration-only managers have no provider.
func (m *Manager) Monitoring() monitor.Provider {
	provider, _ := m.runtime.(monitor.Provider)
	return provider
}

// Load serializes reads from the store while keeping the previous snapshot
// available until a new load succeeds.
func (m *Manager) Load(ctx context.Context) error {
	m.writeMu.Lock()
	defer m.writeMu.Unlock()

	cfg, err := m.store.Load(ctx)
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}
	prepared, err := m.prepare(ctx, &cfg)
	if err != nil {
		return err
	}
	m.publish(&cfg, prepared)
	return nil
}

// Update edits the latest persisted configuration, even before the first Load.
// The edit must not reenter the store or call Load or Update on this manager.
func (m *Manager) Update(ctx context.Context, edit func(*Snapshot) error) error {
	return m.UpdateAudited(ctx, nil, edit)
}

// UpdateAudited commits a successful event alongside the configuration.
// The edit may populate a generated resource ID before the transaction commits.
func (m *Manager) UpdateAudited(ctx context.Context, event *AuditEvent, edit func(*Snapshot) error) error {
	if edit == nil {
		return errors.New("configuration edit is required")
	}
	m.writeMu.Lock()
	defer m.writeMu.Unlock()

	var next *Snapshot
	var prepared PreparedConfig
	update := m.store.Update
	if event != nil {
		store, ok := m.store.(AuditStore)
		if !ok {
			return ErrAuditUnavailable
		}
		update = func(ctx context.Context, fn func(*Snapshot) error) error { return store.UpdateAudited(ctx, event, fn) }
	}
	err := update(ctx, func(cfg *Snapshot) error {
		if err := edit(cfg); err != nil {
			return fmt.Errorf("edit configuration: %w", err)
		}
		// The editor may retain references to nested slices or maps.
		next = cfg.Clone()
		var err error
		prepared, err = m.prepare(ctx, next)
		return err
	})
	if err != nil {
		if prepared != nil {
			prepared.Discard()
		}
		return fmt.Errorf("update configuration: %w", err)
	}
	// Once committed, publication must finish even if the context was canceled.
	m.publish(next, prepared)
	return nil
}

func (m *Manager) prepare(ctx context.Context, cfg *Snapshot) (PreparedConfig, error) {
	if err := Validate(cfg); err != nil {
		return nil, fmt.Errorf("validate configuration: %w", err)
	}
	if m.runtime == nil {
		return nil, nil
	}
	prepared, err := m.runtime.Prepare(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("prepare configuration: %w", err)
	}
	return prepared, nil
}

func (m *Manager) publish(cfg *Snapshot, prepared PreparedConfig) {
	if prepared != nil {
		prepared.Activate()
	}
	m.current.Store(cfg)
}

// Snapshot returns an independent copy of the current configuration.
func (m *Manager) Snapshot() (Snapshot, error) {
	cfg := m.current.Load()
	if cfg == nil {
		return Snapshot{}, ErrNotLoaded
	}
	return *cfg.Clone(), nil
}
