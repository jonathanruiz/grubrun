package app

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"
	"time"

	"charm.land/log/v2"
	"charm.land/ssh"
	"charm.land/wish/v2"
	"charm.land/wish/v2/activeterm"
	"charm.land/wish/v2/logging"
)

// shutdownTimeout bounds how long open sessions get to finish on shutdown.
const shutdownTimeout = 30 * time.Second

// Run starts the SSH server using settings from the environment. It blocks
// until the process receives SIGINT or SIGTERM, then shuts down gracefully.
func Run() {
	cfg := LoadConfig()

	srv, err := wish.NewServer(
		wish.WithAddress(cfg.Addr()),
		wish.WithHostKeyPath(cfg.HostKeyPath),
		// Middleware runs last-to-first: logging wraps activeterm, which
		// wraps the session handler.
		wish.WithMiddleware(
			welcomeMiddleware(),
			activeterm.Middleware(), // reject sessions without a PTY
			logging.StructuredMiddleware(),
		),
	)
	if err != nil {
		log.Fatal("could not create SSH server", "error", err)
	}

	// Stop on Ctrl-C locally and on SIGTERM from `docker stop`.
	done := make(chan os.Signal, 1)
	signal.Notify(done, os.Interrupt, syscall.SIGTERM)

	log.Info("SSH server started", "addr", cfg.Addr(), "api", cfg.APIURL)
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

// welcomeMiddleware is a temporary session handler that greets the user and
// exits. It will be replaced by the Bubble Tea TUI.
func welcomeMiddleware() wish.Middleware {
	return func(next ssh.Handler) ssh.Handler {
		return func(sess ssh.Session) {
			wish.Println(sess, "Welcome to Grub Run, "+sess.User()+"!")
			next(sess)
		}
	}
}
