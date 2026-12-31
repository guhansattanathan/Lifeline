// Package plan defines runtime configuration shared read-only after compilation.
package plan

import (
	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

// Configuration owns one immutable generation. Slices retain configuration
// order for monitoring. Traffic follows direct links, never persisted IDs.
type Configuration struct {
	Settings  domain.GlobalSettings
	Listeners []Listener
	Pools     []Pool
}
