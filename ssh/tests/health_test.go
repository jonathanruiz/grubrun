package tests

import (
	"net"
	"strings"
	"testing"
	"time"

	"grubrun-ssh/app"
)

func TestHealthCheckPassesForRunningServer(t *testing.T) {
	addr := startSSHServer(t, func(*app.Config) {})

	if err := app.HealthCheck(addr, 2*time.Second); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestHealthCheckFailsWhenNothingListens(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := l.Addr().String()
	l.Close()

	if err := app.HealthCheck(addr, time.Second); err == nil {
		t.Fatal("expected an error with nothing listening")
	}
}

// fakeListener accepts connections and hands each to serve.
func fakeListener(t *testing.T, serve func(net.Conn)) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go serve(conn)
		}
	}()
	return l.Addr().String()
}

// An open port isn't enough: the server has to answer like an SSH server.
func TestHealthCheckFailsForSilentServer(t *testing.T) {
	addr := fakeListener(t, func(conn net.Conn) {
		time.Sleep(2 * time.Second)
		conn.Close()
	})

	start := time.Now()
	if err := app.HealthCheck(addr, 200*time.Millisecond); err == nil {
		t.Fatal("expected an error for a server that never answers")
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("took %v, expected to give up after the timeout", elapsed)
	}
}

func TestHealthCheckFailsForNonSSHServer(t *testing.T) {
	addr := fakeListener(t, func(conn net.Conn) {
		conn.Write([]byte("HTTP/1.1 400 Bad Request\r\n"))
		conn.Close()
	})

	err := app.HealthCheck(addr, time.Second)
	if err == nil || !strings.Contains(err.Error(), "unexpected greeting") {
		t.Fatalf("expected an unexpected-greeting error, got %v", err)
	}
}
