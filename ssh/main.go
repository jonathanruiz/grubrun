package main

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"grubrun-ssh/app"
	"grubrun-ssh/app/tui"
)

func main() {
	app.Run(func(ctx context.Context, user string, client *app.Client, cfg app.Config) tea.Model {
		return tui.New(ctx, user, client, tui.ShareLinks{SSHAddr: cfg.PublicSSHAddr, WebURL: cfg.WebURL})
	})
}
