package tests

import (
	"net"
	"testing"
	"time"

	"grubrun-ssh/app"
)

func tcpAddr(ip string, port int) net.Addr {
	return &net.TCPAddr{IP: net.ParseIP(ip), Port: port}
}

func TestConnLimiterAllowsBurstThenRefuses(t *testing.T) {
	l := app.NewConnLimiter(1, 3, 0) // 1 a minute, bursts of 3, no open cap

	for i := range 3 {
		if !l.Accept(tcpAddr("203.0.113.7", 40000+i)) {
			t.Fatalf("connection %d within the burst was refused", i+1)
		}
	}
	if l.Accept(tcpAddr("203.0.113.7", 40100)) {
		t.Fatal("connection past the burst was accepted")
	}
}

func TestConnLimiterRefillsOverTime(t *testing.T) {
	l := app.NewConnLimiter(600, 1, 0) // 10 a second

	if !l.Accept(tcpAddr("203.0.113.7", 1)) {
		t.Fatal("first connection refused")
	}
	if l.Accept(tcpAddr("203.0.113.7", 2)) {
		t.Fatal("second immediate connection accepted")
	}
	time.Sleep(150 * time.Millisecond)
	if !l.Accept(tcpAddr("203.0.113.7", 3)) {
		t.Fatal("connection refused after the bucket refilled")
	}
}

func TestConnLimiterCapsOpenConnections(t *testing.T) {
	l := app.NewConnLimiter(0, 0, 2) // no rate limit, at most 2 open
	a, b, c := tcpAddr("203.0.113.7", 1), tcpAddr("203.0.113.7", 2), tcpAddr("203.0.113.7", 3)

	if !l.Accept(a) || !l.Accept(b) {
		t.Fatal("connections under the cap were refused")
	}
	if l.Accept(c) {
		t.Fatal("connection over the cap was accepted")
	}
	if n := l.OpenConns(a); n != 2 {
		t.Fatalf("OpenConns = %d, want 2", n)
	}

	l.Release(a)
	if !l.Accept(c) {
		t.Fatal("connection refused after one closed")
	}
}

func TestConnLimiterKeepsIPsSeparate(t *testing.T) {
	l := app.NewConnLimiter(1, 1, 1)

	if !l.Accept(tcpAddr("203.0.113.7", 1)) {
		t.Fatal("first IP refused")
	}
	if !l.Accept(tcpAddr("198.51.100.9", 1)) {
		t.Fatal("a second IP was limited by the first one's use")
	}
	if !l.Accept(tcpAddr("2001:db8::1", 1)) {
		t.Fatal("an IPv6 client was limited by the others' use")
	}
	if l.Accept(tcpAddr("2001:db8::1", 2)) {
		t.Fatal("a second port from the same IPv6 address wasn't limited")
	}
}

func TestConnLimiterZeroMeansNoLimit(t *testing.T) {
	l := app.NewConnLimiter(0, 0, 0)
	for i := range 100 {
		if !l.Accept(tcpAddr("203.0.113.7", i)) {
			t.Fatalf("connection %d refused with limits off", i+1)
		}
	}
}
