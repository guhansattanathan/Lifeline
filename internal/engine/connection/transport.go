package connection

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/domain"
	"github.com/guhansattanathan/LifelineLB/internal/engine/affinity"
	"github.com/guhansattanathan/LifelineLB/internal/engine/plan"
)

var ErrRequest = errors.New("backend request requires a URL")

func newTransport(p *plan.Pool) *http.Transport {
	tr := &http.Transport{
		DialContext:           dialer(p),
		ResponseHeaderTimeout: p.ResponseTimeout,
		ExpectContinueTimeout: time.Second,
		IdleConnTimeout:       90 * time.Second,
		MaxIdleConns:          64,
		MaxIdleConnsPerHost:   8,
		DisableCompression:    true,
	}
	if p.TLSEnabled {
		tr.DialTLSContext = tr.DialContext
	}
	return tr
}

// RoundTrip sends a single request to the reserved endpoint without following
// redirects. Preserve the original Host and leave the caller's URL untouched.
func (r *Reservation) RoundTrip(req *http.Request) (*http.Response, error) {
	u := r.upstream
	if u.http == nil || req == nil || req.URL == nil {
		if req != nil && req.Body != nil {
			req.Body.Close()
		}
		r.release()
		if u.http == nil {
			return nil, ErrProtocol
		}
		return nil, ErrRequest
	}
	out := req.Clone(req.Context())
	policy := u.spec.Affinity
	cookie := policy != nil && policy.Type == domain.AffinityCookie
	if cookie {
		affinity.Strip(out.Header, policy.CookieName)
	}
	out.RequestURI = ""
	if out.Host == "" {
		out.Host = req.URL.Host
	}
	out.URL.Host = r.lease.Server().Endpoint
	out.URL.User = nil
	out.URL.Opaque = ""
	out.URL.Scheme = "http"
	if u.spec.TLSEnabled {
		out.URL.Scheme = "https"
	}
	start := time.Now()
	resp, err := u.http.RoundTrip(out)
	if req.Context().Err() == nil && u.spec.Check != nil && u.spec.Check.PassiveEnabled {
		r.lease.ObserveTraffic(err == nil && resp.StatusCode < 500)
	}
	if err != nil {
		if req.Context().Err() == nil {
			r.lease.ForgetSession()
		}
		r.release()
		return nil, err
	}
	r.lease.ObserveResponse(time.Since(start))
	if cookie {
		affinity.Apply(resp.Header, policy, r.lease.NewCookie())
	}
	if resp.Body == http.NoBody {
		r.release()
		return resp, nil
	}
	body := &responseBody{ReadCloser: resp.Body, reservation: r}
	if rw, ok := resp.Body.(io.ReadWriteCloser); ok {
		// An upgraded connection can remain writable after its read side ends.
		body.upgraded = true
		resp.Body = struct {
			*responseBody
			io.Writer
		}{body, rw}
	} else {
		resp.Body = body
	}
	body.stop = context.AfterFunc(req.Context(), func() { body.close() })
	return resp, nil
}

type responseBody struct {
	io.ReadCloser
	reservation *Reservation
	upgraded    bool
	stop        func() bool
	once        sync.Once
	err         error
}

func (b *responseBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err != nil && !b.upgraded {
		b.Close()
	}
	return n, err
}

func (b *responseBody) Close() error {
	b.stop()
	return b.close()
}

func (b *responseBody) close() error {
	b.once.Do(func() { b.err = b.ReadCloser.Close(); b.reservation.release() })
	return b.err
}
