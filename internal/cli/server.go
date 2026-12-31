package cli

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/api"
	"github.com/guhansattanathan/LifelineLB/internal/control/auth"
	"github.com/guhansattanathan/LifelineLB/internal/control/config"
	"github.com/guhansattanathan/LifelineLB/internal/control/store/sqlite"
	"github.com/guhansattanathan/LifelineLB/internal/engine"
)

func Start(ctx context.Context) (err error) {
	path, err := keyPath()
	if err != nil {
		return err
	}
	key := auth.NewKey()
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(home, ".lifeline")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	db, err := sqlite.Open(filepath.Join(dir, "lifeline.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	snapshot, err := db.Load(ctx)
	if err != nil {
		return err
	}
	allowCreate := true
	for _, c := range snapshot.Certificates {
		if len(c.SealedKey) != 0 {
			allowCreate = false
			break
		}
	}
	keys, err := TLSKeys(filepath.Join(dir, "tls.master"), allowCreate)
	if err != nil {
		return err
	}
	for i := range snapshot.Certificates {
		c := &snapshot.Certificates[i]
		if len(c.SealedKey) != 0 {
			if _, err := keys.Identity(c); err != nil {
				return err
			}
		}
	}
	runtime := engine.NewWithKeys(keys)
	defer func() {
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if shutdownErr := runtime.Shutdown(shutdown); shutdownErr != nil {
			err = errors.Join(err, shutdownErr)
		}
	}()
	manager := config.NewManagerWithRuntime(db, runtime)
	if err := manager.Load(ctx); err != nil {
		return err
	}
	srv := api.NewManagementServerWithKeys(key, manager, keys)
	return Run(ctx, srv, func() error { return SaveKey(path, key) })
}

func Run(ctx context.Context, srv *http.Server, onListen func() error) error {
	ln, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		return err
	}
	if err := onListen(); err != nil {
		ln.Close()
		return err
	}
	log.Printf("Management API listening at http://%s", ln.Addr())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdown); err != nil {
			_ = srv.Close()
			return err
		}
		if err := <-done; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}
