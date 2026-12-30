// Package api serves the local Lifeline management API.
package api

import (
	"net/http"
	"time"
)

// NewServer returns an unstarted management server. The caller owns its lifecycle.
func NewServer() *http.Server {
	return &http.Server{
		Addr:              "127.0.0.1:9090",
		Handler:           newRouter(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}
}
