package cli

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/api"
	"github.com/guhansattanathan/LifelineLB/internal/control/auth"
)

func Start(ctx context.Context) error {
	path, err := keyPath()
	if err != nil {
		return err
	}
	key := auth.NewKey()
	srv := api.NewServerWithKey(key)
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
