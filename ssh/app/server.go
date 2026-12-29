package app

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/log/v2"
	"charm.land/ssh"
	"charm.land/wish/v2"
	"charm.land/wish/v2/activeterm"
	bm "charm.land/wish/v2/bubbletea"
	"charm.land/wish/v2/logging"
)

// shutdownTimeout bounds how long open sessions get to finish on shutdown.
const shutdownTimeout = 30 * time.Second

// ModelFunc builds the Bubble Tea model for one SSH session. ctx is cancelled
// when the session ends; client talks to the grubrun backend; cfg carries
// settings the TUI shows, like share links. Taking the model
// from the caller keeps this package free of the TUI, which itself imports
// this package for the API client.
type ModelFunc func(ctx context.Context, user string, client *Client, cfg Config) tea.Model

// NewServer builds the SSH server for cfg, serving the model newModel builds
// to each session. The caller starts it (ListenAndServe, or Serve with its
// own listener in tests).
func NewServer(cfg Config, newModel ModelFunc) (*ssh.Server, error) {
	client := NewClient(cfg.APIURL)

	// Wish calls this for every new session.
	teaHandler := func(sess ssh.Session) (tea.Model, []tea.ProgramOption) {
		return newModel(sess.Context(), sess.User(), client, cfg), nil
	}

	return wish.NewServer(
		wish.WithAddress(cfg.Addr()),
		wish.WithHostKeyPath(cfg.HostKeyPath),
		withHandshakeTimeout(cfg.HandshakeTimeout),
		wish.WithIdleTimeout(cfg.IdleTimeout),
		wish.WithMaxTimeout(cfg.MaxTimeout),
		withConnLimiter(NewConnLimiter(cfg.ConnRatePerMinute, cfg.ConnBurst, cfg.MaxConnsPerIP)),
		// Middleware runs last-to-first: logging wraps activeterm, which
		// wraps the Bubble Tea program.
		wish.WithMiddleware(
			bm.Middleware(teaHandler),
			activeterm.Middleware(), // reject sessions without a PTY
			logging.StructuredMiddleware(),
		),
	)
}

// withHandshakeTimeout sets ssh.Server.HandshakeTimeout, which Wish has no
// option for.
func withHandshakeTimeout(d time.Duration) ssh.Option {
	return func(s *ssh.Server) error {
		s.HandshakeTimeout = d
		return nil
	}
}

// Run starts the SSH server using settings from the environment, serving the
// model newModel builds to each session. It blocks until the process receives
// SIGINT or SIGTERM, then shuts down gracefully.
func Run(newModel ModelFunc) {
	cfg := LoadConfig()

	srv, err := NewServer(cfg, newModel)
	if err != nil {
		log.Fatal("could not create SSH server", "error", err)
	}

	// Stop on Ctrl-C locally and on SIGTERM from `docker stop`.
	done := make(chan os.Signal, 1)
	signal.Notify(done, os.Interrupt, syscall.SIGTERM)

	log.Info("SSH server started", "addr", cfg.Addr(), "api", cfg.APIURL,
		"handshake_timeout", cfg.HandshakeTimeout, "idle_timeout", cfg.IdleTimeout, "max_timeout", cfg.MaxTimeout,
		"conn_rate_per_minute", cfg.ConnRatePerMinute, "conn_burst", cfg.ConnBurst, "max_conns_per_ip", cfg.MaxConnsPerIP)
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, ssh.ErrServerClosed) {
			log.Error("SSH server stopped", "error", err)
			done <- nil
		}
	}()

	<-done
	log.Info("Stopping SSH server")
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil && !errors.Is(err, ssh.ErrServerClosed) {
		log.Error("could not stop SSH server", "error", err)
	}
}
