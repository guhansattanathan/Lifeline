// Package api serves the local Lifeline management API.
package api

import (
	"net/http"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/auth"
	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/control/keystore"
)

const DefaultAddr = "127.0.0.1:9090"

// NewServer returns an unstarted management server. The caller owns its lifecycle.
func NewServer() *http.Server {
	return NewServerWithKey(auth.NewKey())
}

// NewServerWithKey uses a fresh, per-process owner key shared with the CLI.
func NewServerWithKey(key auth.Key) *http.Server {
	return NewManagementServer(key, nil)
}

// NewManagementServer serves configuration routes when a manager is supplied.
func NewManagementServer(key auth.Key, manager *config.Manager) *http.Server {
	return NewManagementServerWithKeys(key, manager, nil)
}

// NewManagementServerWithKeys also enables local private-key uploads.
func NewManagementServerWithKeys(key auth.Key, manager *config.Manager, keys *keystore.Keys) *http.Server {
	return &http.Server{
		Addr:              DefaultAddr,
		Handler:           newRouter(auth.New(key, time.Now), manager, keys),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}
}
