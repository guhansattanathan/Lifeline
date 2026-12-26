package domain

import "time"

type Protocol string
type ListenerMode string
type TLSMode string

const (
	ProtocolTCP  Protocol = "tcp"
	ProtocolHTTP Protocol = "http"

	ModeL4 ListenerMode = "L4"
	ModeL7 ListenerMode = "L7"

	TLSDisabled    TLSMode = "disabled"
	TLSTermination TLSMode = "termination"
	TLSPassthrough TLSMode = "passthrough"

	// BindDualStack requests both IPv4 and IPv6 on all interfaces.
	BindDualStack = "*"
)

// Listener describes one configured entry point, independent of live sockets.
type Listener struct {
	ID                string
	Name              string
	Description       string
	BindAddress       string // IPv4 or IPv6 literal, or BindDualStack.
	Port              uint16
	Protocol          Protocol
	TLSMode           TLSMode
	TLSPolicyID       *string
	DefaultPoolID     string
	RoutingPolicyID   *string // Optional for HTTP listeners only.
	RateLimitPolicyID *string
	MaxConnections    uint32 // Zero means unlimited.
	IdleTimeout       time.Duration
	IsEnabled         bool
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// NewListener supplies defaults before applying user settings.
func NewListener() Listener {
	return Listener{
		BindAddress: "0.0.0.0",
		TLSMode:     TLSDisabled,
		IdleTimeout: time.Minute,
		IsEnabled:   true,
	}
}

// Mode returns the routing layer or an empty value for an unknown protocol.
func (l Listener) Mode() ListenerMode {
	switch l.Protocol {
	case ProtocolTCP:
		return ModeL4
	case ProtocolHTTP:
		return ModeL7
	default:
		return ""
	}
}
