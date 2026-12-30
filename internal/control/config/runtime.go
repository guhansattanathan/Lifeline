package config

import "context"

// Runtime prepares validated configuration for the traffic engine.
type Runtime interface {
	// Prepare treats cfg as read-only and performs all fallible setup without
	// changing the active configuration. On failure, including cancellation,
	// it releases partially acquired resources and returns nil and an error.
	//
	// On success, the caller must call exactly one of Activate or Discard.
	// Cancellation after Prepare returns does not invalidate the result.
	Prepare(ctx context.Context, cfg *Snapshot) (PreparedConfig, error)
}

// PreparedConfig owns the resources staged by a successful Prepare call.
type PreparedConfig interface {
	// Activate publishes the prepared configuration atomically and transfers
	// ownership of its resources to the runtime. Activation must not fail.
	Activate()

	// Discard releases staged resources and leaves the active configuration intact.
	Discard()
}
