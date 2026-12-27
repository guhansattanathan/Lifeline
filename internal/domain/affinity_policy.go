package domain

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

type AffinityType string
type SameSite string

const (
	AffinitySourceIP AffinityType = "source_ip"
	AffinityCookie   AffinityType = "cookie"
	SameSiteLax      SameSite     = "lax"
	SameSiteStrict   SameSite     = "strict"
	SameSiteNone     SameSite     = "none"
)

// AffinityPolicy holds reusable settings. Each pool owns its runtime associations.
type AffinityPolicy struct {
	ID             string
	Name           string
	Description    string
	Type           AffinityType
	TTL            time.Duration
	CookieName     string
	CookieSecure   bool
	CookieHTTPOnly bool
	CookieSameSite SameSite
	IsEnabled      bool
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func NewAffinityPolicy() AffinityPolicy {
	return AffinityPolicy{
		Type:           AffinitySourceIP,
		TTL:            30 * time.Minute,
		CookieName:     "lifeline_session",
		CookieSecure:   true,
		CookieHTTPOnly: true,
		CookieSameSite: SameSiteLax,
		IsEnabled:      true,
	}
}

func (p AffinityPolicy) Validate() error {
	if strings.TrimSpace(p.Name) == "" {
		return fmt.Errorf("affinity policy requires a name")
	}
	if p.TTL <= 0 {
		return fmt.Errorf("affinity TTL must be positive")
	}
	switch p.Type {
	case AffinitySourceIP:
		return nil
	case AffinityCookie:
		if err := (&http.Cookie{Name: p.CookieName}).Valid(); err != nil {
			return fmt.Errorf("invalid affinity cookie: %w", err)
		}
		switch p.CookieSameSite {
		case SameSiteLax, SameSiteStrict:
		case SameSiteNone:
			if !p.CookieSecure {
				return fmt.Errorf("SameSite=None requires a secure cookie")
			}
		default:
			return fmt.Errorf("unknown SameSite setting %q", p.CookieSameSite)
		}
		return nil
	default:
		return fmt.Errorf("unknown affinity type %q", p.Type)
	}
}

// ValidateForPool checks the pool protocol. Client-facing HTTPS depends on the listener.
func (p AffinityPolicy) ValidateForPool(pool BackendPool) error {
	if err := p.Validate(); err != nil {
		return err
	}
	if pool.Protocol == ProtocolHTTP || (pool.Protocol == ProtocolTCP && p.Type == AffinitySourceIP) {
		return nil
	}
	return fmt.Errorf("affinity type %q is incompatible with pool protocol %q", p.Type, pool.Protocol)
}
