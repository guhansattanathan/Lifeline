// Package api serves the local Lifeline management API.
package api

import (
	"github.com/guhansattanathan/LifelineLB/internal/control/auth"
	"net/http"
	"time"
)

const DefaultAddr = "127.0.0.1:9090"

// NewServer returns an unstarted management server. The caller owns its lifecycle.
func NewServer() *http.Server {
	return NewServerWithKey(auth.NewKey())
}

// NewServerWithKey uses a fresh, per-process owner key shared with the CLI.
func NewServerWithKey(key auth.Key) *http.Server {
	return &http.Server{
		Addr:              DefaultAddr,
		Handler:           newRouter(auth.New(key, time.Now)),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}
}
