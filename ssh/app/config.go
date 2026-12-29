// Package app contains the grubrun SSH client: a Wish server that serves a
// Bubble Tea TUI and talks to the grubrun backend over its HTTP/WebSocket API.
// It is kept separate from package main so it can be exercised by tests in the
// grubrun-ssh/tests package.
package app

import (
	"net"
	"os"
	"strconv"
	"time"

	"charm.land/log/v2"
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

	// Connection time limits, so abandoned or malicious connections don't
	// hold server resources forever. Zero means no limit.

	// HandshakeTimeout is how long a new connection gets to complete the SSH
	// handshake. Without it, a client that connects and sends nothing (common
	// from bots on port 22) holds its connection indefinitely.
	HandshakeTimeout time.Duration
	// IdleTimeout closes a connection with no traffic in either direction for
	// this long. Keystrokes, screen updates (such as a live order arriving)
	// and the client's SSH keepalives all count as traffic.
	IdleTimeout time.Duration
	// MaxTimeout closes every connection this long after it opened, whatever
	// it is doing: the hard cap behind IdleTimeout, for sessions kept busy
	// by keepalives or updates.
	MaxTimeout time.Duration

	// Per-IP connection limits (see ConnLimiter). Zero turns one off.

	// ConnRatePerMinute is how many new connections an IP may open per
	// minute on average, with up to ConnBurst at once.
	ConnRatePerMinute int
	ConnBurst         int
	// MaxConnsPerIP is how many connections an IP may have open together.
	MaxConnsPerIP int
}

// Default connection time limits. A run is collected in minutes, so these
// leave lots of room for real use.
const (
	DefaultHandshakeTimeout = 30 * time.Second
	DefaultIdleTimeout      = 30 * time.Minute
	DefaultMaxTimeout       = 4 * time.Hour
)

// Default per-IP connection limits. A person rarely needs more than a few
// sessions; a group behind one shared IP (an office NAT) may need the
// limits raised.
const (
	DefaultConnRatePerMinute = 10
	DefaultConnBurst         = 10
	DefaultMaxConnsPerIP     = 20
)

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

		HandshakeTimeout: getDuration("SSH_HANDSHAKE_TIMEOUT", DefaultHandshakeTimeout),
		IdleTimeout:      getDuration("SSH_IDLE_TIMEOUT", DefaultIdleTimeout),
		MaxTimeout:       getDuration("SSH_MAX_TIMEOUT", DefaultMaxTimeout),

		ConnRatePerMinute: getInt("SSH_CONN_RATE_PER_MINUTE", DefaultConnRatePerMinute),
		ConnBurst:         getInt("SSH_CONN_BURST", DefaultConnBurst),
		MaxConnsPerIP:     getInt("SSH_MAX_CONNS_PER_IP", DefaultMaxConnsPerIP),
	}
}

// getInt reads key as a whole number ("0" turns the limit off). If it is
// unset, empty or invalid, it returns fallback; an invalid value is logged.
func getInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		log.Warn("ignoring invalid number, using default", "var", key, "value", v, "default", fallback)
		return fallback
	}
	return n
}

// getDuration reads key as a Go duration such as "30m" or "4h" ("0" turns the
// limit off). If it is unset, empty or invalid, it returns fallback; an
// invalid value is logged so a typo doesn't silently remove a limit.
func getDuration(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < 0 {
		log.Warn("ignoring invalid duration, using default", "var", key, "value", v, "default", fallback)
		return fallback
	}
	return d
}

// getEnv returns the value of key, or fallback if it is unset or empty.
func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
