// Package app contains the grubrun SSH client: a Wish server that serves a
// Bubble Tea TUI and talks to the grubrun backend over its HTTP/WebSocket API.
// It is kept separate from package main so it can be exercised by tests in the
// grubrun-ssh/tests package.
package app

import (
	"net"
	"os"
)

// Config holds the runtime settings for the SSH server, read from the
// environment so the same binary works locally and in a container.
type Config struct {
	// Host is the interface the SSH server listens on.
	Host string
	// Port is the port the SSH server listens on.
	Port string
	// HostKeyPath is where the server's SSH host key lives. Wish generates it
	// on first start if it does not exist; persist it so clients don't see a
	// changed host key on every redeploy.
	HostKeyPath string
	// APIURL is the base URL of the grubrun backend (HTTP and WebSocket).
	APIURL string

	// PublicSSHAddr is the host:port people use to reach this SSH server,
	// e.g. "grubrun.example.com:23234". Optional: it is only shown in share
	// hints, and the SSH hint is hidden when it is empty.
	PublicSSHAddr string
	// WebURL is the public URL of the web client, e.g.
	// "https://grubrun.example.com". Optional: it is only shown in share
	// hints, and the web hint is hidden when it is empty.
	WebURL string
}

// Addr returns the host:port the SSH server listens on.
func (c Config) Addr() string {
	return net.JoinHostPort(c.Host, c.Port)
}

// LoadConfig builds a Config from environment variables, falling back to
// defaults suitable for local development.
func LoadConfig() Config {
	return Config{
		Host:        getEnv("SSH_HOST", "0.0.0.0"),
		Port:        getEnv("SSH_PORT", "23234"),
		HostKeyPath: getEnv("SSH_HOST_KEY_PATH", ".ssh/id_ed25519"),
		APIURL:      getEnv("GRUBRUN_API_URL", "http://localhost:8000"),

		PublicSSHAddr: os.Getenv("SSH_PUBLIC_ADDR"),
		WebURL:        os.Getenv("GRUBRUN_WEB_URL"),
	}
}

// getEnv returns the value of key, or fallback if it is unset or empty.
func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
