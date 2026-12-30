package cmd_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/cli"
	"github.com/guhansattanathan/LifelineLB/internal/control/api"
)

func TestStartAndShutdown(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	srv := api.NewServer()
	srv.Addr = "127.0.0.1:0"
	ready := make(chan string, 1)
	srv.BaseContext = func(ln net.Listener) context.Context {
		ready <- ln.Addr().String()
		return context.Background()
	}
	done := make(chan error, 1)
	go func() { done <- cli.Run(ctx, srv, func() error { return nil }) }()
	select {
	case addr := <-ready:
		client := http.Client{Timeout: 3 * time.Second}
		res, err := client.Get("http://" + addr + "/api/v1/health")
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil || res.StatusCode != 200 || string(body) != `{"status":"ok"}` {
			t.Fatalf("health %d %s %v", res.StatusCode, body, err)
		}
	case err := <-done:
		t.Fatalf("early exit: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not shut down")
	}
}
