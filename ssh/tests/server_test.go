package tests

import (
	"context"
	"io"
	"net"
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	gossh "golang.org/x/crypto/ssh"

	"grubrun-ssh/app"
)

// quietModel draws one line and then waits, so a session using it sends no
// traffic unless the client does.
type quietModel struct{}

func (quietModel) Init() tea.Cmd                         { return nil }
func (m quietModel) Update(tea.Msg) (tea.Model, tea.Cmd) { return m, nil }
func (quietModel) View() tea.View                        { return tea.NewView("hi") }

// startSSHServer runs the real SSH server (app.NewServer) on a random local
// port and returns its address. Every timeout and limit is off unless set
// changes it.
func startSSHServer(t *testing.T, set func(*app.Config)) string {
	t.Helper()
	cfg := app.Config{
		Host:        "127.0.0.1",
		Port:        "0",
		HostKeyPath: filepath.Join(t.TempDir(), "id_ed25519"),
		APIURL:      "http://127.0.0.1:1", // unused by quietModel
	}
	set(&cfg)
	srv, err := app.NewServer(cfg, func(context.Context, string, *app.Client, app.Config) tea.Model {
		return quietModel{}
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	go srv.Serve(l)
	t.Cleanup(func() { srv.Close() })
	return l.Addr().String()
}

// dialSSH connects as an SSH client, returning the error if the server
// refuses.
func dialSSH(addr string) (*gossh.Client, error) {
	return gossh.Dial("tcp", addr, &gossh.ClientConfig{
		User:            "ada",
		HostKeyCallback: gossh.InsecureIgnoreHostKey(),
		Timeout:         5 * time.Second,
	})
}

// openSession connects as an SSH client and starts a shell with a PTY (the
// server rejects sessions without one), discarding its output. It returns
// the client connection and a channel closed when the session ends.
func openSession(t *testing.T, addr string) (*gossh.Client, <-chan struct{}) {
	t.Helper()
	client, err := dialSSH(addr)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { client.Close() })

	sess, err := client.NewSession()
	if err != nil {
		t.Fatalf("new session: %v", err)
	}
	sess.Stdout = io.Discard
	sess.Stderr = io.Discard
	if err := sess.RequestPty("xterm-256color", 24, 80, gossh.TerminalModes{}); err != nil {
		t.Fatalf("request pty: %v", err)
	}
	if err := sess.Shell(); err != nil {
		t.Fatalf("shell: %v", err)
	}

	ended := make(chan struct{})
	go func() {
		sess.Wait()
		close(ended)
	}()
	return client, ended
}

// waitEnded fails the test unless ended closes within [min, max] of start.
func waitEnded(t *testing.T, ended <-chan struct{}, start time.Time, min, max time.Duration) {
	t.Helper()
	select {
	case <-ended:
		if elapsed := time.Since(start); elapsed < min {
			t.Fatalf("session ended after %v, expected at least %v", elapsed, min)
		}
	case <-time.After(max - time.Since(start)):
		t.Fatalf("session still open after %v", max)
	}
}

// A connection that never starts the SSH handshake is dropped.
func TestSSHServerDropsStalledHandshake(t *testing.T) {
	addr := startSSHServer(t, func(c *app.Config) { c.HandshakeTimeout = 300 * time.Millisecond })

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	start := time.Now()

	// Send nothing. The server writes its version line, then should hang up.
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.Copy(io.Discard, conn); err != nil {
		t.Fatalf("expected the server to close the connection, got %v", err)
	}
	if elapsed := time.Since(start); elapsed < 250*time.Millisecond || elapsed > 2*time.Second {
		t.Fatalf("connection closed after %v, expected about 300ms", elapsed)
	}
}

// A session with no traffic either way is closed after the idle timeout.
func TestSSHServerClosesIdleSession(t *testing.T) {
	addr := startSSHServer(t, func(c *app.Config) { c.IdleTimeout = 500 * time.Millisecond })

	start := time.Now()
	_, ended := openSession(t, addr)
	waitEnded(t, ended, start, 400*time.Millisecond, 5*time.Second)
}

// A busy session is still closed at the max timeout: traffic resets the idle
// timer but not this one.
func TestSSHServerClosesSessionAtMaxTimeout(t *testing.T) {
	addr := startSSHServer(t, func(c *app.Config) {
		c.IdleTimeout = 300 * time.Millisecond
		c.MaxTimeout = 1200 * time.Millisecond
	})

	start := time.Now()
	client, ended := openSession(t, addr)

	// Keep traffic flowing well inside the idle timeout, like a client with
	// ServerAliveInterval set.
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ended:
				return
			case <-ticker.C:
				client.SendRequest("keepalive@openssh.com", true, nil)
			}
		}
	}()

	// Outlives several idle timeouts, then ends at the max.
	waitEnded(t, ended, start, time.Second, 5*time.Second)
}

// Connections past an IP's burst are closed before the handshake.
func TestSSHServerRateLimitsConnections(t *testing.T) {
	addr := startSSHServer(t, func(c *app.Config) {
		c.ConnRatePerMinute = 1
		c.ConnBurst = 2
	})

	for i := range 2 {
		client, err := dialSSH(addr)
		if err != nil {
			t.Fatalf("connection %d within the burst failed: %v", i+1, err)
		}
		client.Close()
	}
	if client, err := dialSSH(addr); err == nil {
		client.Close()
		t.Fatal("connection past the burst succeeded")
	}
}

// An IP can't hold more than MaxConnsPerIP connections open; closing one
// frees a slot.
func TestSSHServerCapsOpenConnectionsPerIP(t *testing.T) {
	addr := startSSHServer(t, func(c *app.Config) { c.MaxConnsPerIP = 1 })

	first, err := dialSSH(addr)
	if err != nil {
		t.Fatalf("first connection failed: %v", err)
	}
	if client, err := dialSSH(addr); err == nil {
		client.Close()
		t.Fatal("second open connection succeeded")
	}

	first.Close()
	// The server notices the close asynchronously.
	deadline := time.Now().Add(2 * time.Second)
	for {
		client, err := dialSSH(addr)
		if err == nil {
			client.Close()
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("connection still refused after the first closed: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
