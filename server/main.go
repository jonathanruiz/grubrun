package main

import (
	"fmt"
	"os"
	"time"

	"grubrun/app"
)

func main() {
	// `grubrun healthcheck` is Docker's healthcheck: it asks the running
	// server for /healthz and exits 0 if healthy, 1 if not.
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		if err := app.HealthCheck(app.HealthURL, 2*time.Second); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	app.Run()
}
