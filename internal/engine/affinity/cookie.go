package affinity

import (
	"net/http"
	"strings"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
)

// Token rejects ambiguous duplicate cookies. An unknown value is a miss.
func Token(req *http.Request, name string) string {
	cookies := req.CookiesNamed(name)
	if len(cookies) != 1 {
		return ""
	}
	return cookies[0].Value
}

// Strip removes only the proxy-owned cookie from an outbound request copy.
func Strip(h http.Header, name string) {
	lines := h.Values("Cookie")
	h.Del("Cookie")
	for _, line := range lines {
		var keep []string
		for _, pair := range strings.Split(line, ";") {
			key, _, _ := strings.Cut(pair, "=")
			if strings.TrimSpace(key) != name {
				keep = append(keep, strings.TrimSpace(pair))
			}
		}
		if len(keep) > 0 {
			h.Add("Cookie", strings.Join(keep, "; "))
		}
	}
}

// Apply preserves application cookies but prevents an upstream from replacing
// the proxy's association. Hits retain their original absolute expiry.
func Apply(h http.Header, p *domain.AffinityPolicy, token string) {
	lines := h.Values("Set-Cookie")
	h.Del("Set-Cookie")
	for _, line := range lines {
		key, _, _ := strings.Cut(line, "=")
		if strings.TrimSpace(key) != p.CookieName {
			h.Add("Set-Cookie", line)
		}
	}
	if token == "" {
		return
	}
	same := http.SameSiteLaxMode
	switch p.CookieSameSite {
	case domain.SameSiteStrict:
		same = http.SameSiteStrictMode
	case domain.SameSiteNone:
		same = http.SameSiteNoneMode
	}
	seconds := int((p.TTL-1)/time.Second) + 1
	cookie := http.Cookie{Name: p.CookieName, Value: token, Path: "/", MaxAge: seconds, Secure: p.CookieSecure, HttpOnly: p.CookieHTTPOnly, SameSite: same}
	h.Add("Set-Cookie", cookie.String())
}
