package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/tsureshkumar/incubate/rex-orch-cli/internal/cli"
)

func main() {
	app, err := cli.NewDefaultApp()
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(cli.ExitRuntime)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	os.Exit(app.Run(ctx, os.Args[1:]))
}
