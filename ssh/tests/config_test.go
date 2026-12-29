package tests

import (
	"testing"
	"time"

	"grubrun-ssh/app"
)

// configEnvVars are the environment variables LoadConfig reads.
var configEnvVars = []string{
	"SSH_HOST", "SSH_PORT", "SSH_HOST_KEY_PATH", "GRUBRUN_API_URL",
	"SSH_PUBLIC_ADDR", "GRUBRUN_WEB_URL",
	"SSH_HANDSHAKE_TIMEOUT", "SSH_IDLE_TIMEOUT", "SSH_MAX_TIMEOUT",
	"SSH_CONN_RATE_PER_MINUTE", "SSH_CONN_BURST", "SSH_MAX_CONNS_PER_IP",
}

// clearConfigEnv blanks every config variable for the duration of the test so
// values from the developer's shell don't leak in. LoadConfig treats an empty
// value the same as unset.
func clearConfigEnv(t *testing.T) {
	t.Helper()
	for _, k := range configEnvVars {
		t.Setenv(k, "")
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	clearConfigEnv(t)

	got := app.LoadConfig()
	want := app.Config{
		Host:        "0.0.0.0",
		Port:        "23234",
		HostKeyPath: ".ssh/id_ed25519",
		APIURL:      "http://localhost:8000",

		HandshakeTimeout: 30 * time.Second,
		IdleTimeout:      30 * time.Minute,
		MaxTimeout:       4 * time.Hour,

		ConnRatePerMinute: 10,
		ConnBurst:         10,
		MaxConnsPerIP:     20,
	}

	if got != want {
		t.Fatalf("LoadConfig() = %+v, want %+v", got, want)
	}
}

func TestLoadConfigEnvOverrides(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("SSH_HOST", "127.0.0.1")
	t.Setenv("SSH_PORT", "2222")
	t.Setenv("SSH_HOST_KEY_PATH", "/app/.ssh/id_ed25519")
	t.Setenv("GRUBRUN_API_URL", "http://server:8000")
	t.Setenv("SSH_PUBLIC_ADDR", "grubrun.example.com:23234")
	t.Setenv("GRUBRUN_WEB_URL", "https://grubrun.example.com")
	t.Setenv("SSH_HANDSHAKE_TIMEOUT", "10s")
	t.Setenv("SSH_IDLE_TIMEOUT", "5m")
	t.Setenv("SSH_MAX_TIMEOUT", "1h30m")
	t.Setenv("SSH_CONN_RATE_PER_MINUTE", "30")
	t.Setenv("SSH_CONN_BURST", "5")
	t.Setenv("SSH_MAX_CONNS_PER_IP", "0")

	got := app.LoadConfig()
	want := app.Config{
		Host:        "127.0.0.1",
		Port:        "2222",
		HostKeyPath: "/app/.ssh/id_ed25519",
		APIURL:      "http://server:8000",

		PublicSSHAddr: "grubrun.example.com:23234",
		WebURL:        "https://grubrun.example.com",

		HandshakeTimeout: 10 * time.Second,
		IdleTimeout:      5 * time.Minute,
		MaxTimeout:       90 * time.Minute,

		ConnRatePerMinute: 30,
		ConnBurst:         5,
		MaxConnsPerIP:     0,
	}

	if got != want {
		t.Fatalf("LoadConfig() = %+v, want %+v", got, want)
	}
}

func TestConfigAddr(t *testing.T) {
	tests := []struct {
		name string
		cfg  app.Config
		want string
	}{
		{"ipv4", app.Config{Host: "0.0.0.0", Port: "23234"}, "0.0.0.0:23234"},
		{"hostname", app.Config{Host: "localhost", Port: "22"}, "localhost:22"},
		{"ipv6", app.Config{Host: "::1", Port: "23234"}, "[::1]:23234"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.cfg.Addr(); got != tt.want {
				t.Fatalf("Addr() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLoadConfigTimeouts(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  time.Duration
	}{
		{"zero turns the limit off", "0", 0},
		{"invalid falls back to the default", "30 minutes", app.DefaultIdleTimeout},
		{"negative falls back to the default", "-5m", app.DefaultIdleTimeout},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearConfigEnv(t)
			t.Setenv("SSH_IDLE_TIMEOUT", tt.value)

			if got := app.LoadConfig().IdleTimeout; got != tt.want {
				t.Fatalf("IdleTimeout = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestLoadConfigConnLimits(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  int
	}{
		{"zero turns the limit off", "0", 0},
		{"invalid falls back to the default", "lots", app.DefaultMaxConnsPerIP},
		{"negative falls back to the default", "-1", app.DefaultMaxConnsPerIP},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearConfigEnv(t)
			t.Setenv("SSH_MAX_CONNS_PER_IP", tt.value)

			if got := app.LoadConfig().MaxConnsPerIP; got != tt.want {
				t.Fatalf("MaxConnsPerIP = %d, want %d", got, tt.want)
			}
		})
	}
}
