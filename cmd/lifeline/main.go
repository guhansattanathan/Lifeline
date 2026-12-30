package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/guhansattanathan/LifelineLB/internal/cli"
	"github.com/guhansattanathan/LifelineLB/internal/control/api"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "dashboard" {
		if err := cli.Dashboard("http://" + api.DefaultAddr); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) != 2 || os.Args[1] != "start" {
		log.Fatal("Usage: lifeline start | dashboard")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := cli.Start(ctx); err != nil {
		log.Fatal(err)
	}
}
