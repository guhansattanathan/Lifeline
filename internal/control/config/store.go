package config

import "context"

// Store provides persistent configuration for the configuration manager.
type Store interface {
	// Load returns a consistent snapshot that the caller can modify independently.
	Load(ctx context.Context) (Snapshot, error)

	// Update reads the latest snapshot, applies edit, and saves the result
	// atomically. If edit returns an error, the store discards the changes.
	// The callback must not call back into the store.
	Update(ctx context.Context, edit func(*Snapshot) error) error
}
