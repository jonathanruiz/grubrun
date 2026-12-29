package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"

	"grubrun-ssh/app"
	"grubrun-ssh/app/tui"
)

func main() {
	// `grubrun-ssh healthcheck` is Docker's healthcheck: it connects to the
	// SSH server in this container and exits 0 if it answers, 1 if not.
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		addr := net.JoinHostPort("127.0.0.1", app.LoadConfig().Port)
		if err := app.HealthCheck(addr, 2*time.Second); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	app.Run(func(ctx context.Context, user string, client *app.Client, cfg app.Config) tea.Model {
		return tui.New(ctx, user, client, tui.ShareLinks{SSHAddr: cfg.PublicSSHAddr, WebURL: cfg.WebURL})
	})
}
