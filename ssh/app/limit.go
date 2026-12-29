package app

import (
	"net"
	"sync"

	"charm.land/log/v2"
	"charm.land/ssh"
	lru "github.com/hashicorp/golang-lru/v2"
	"golang.org/x/time/rate"
)

// maxTrackedIPs bounds how many per-IP rate limiters are kept. The least
// recently seen IP's limiter is dropped first, so memory stays bounded even
// when connections come from many addresses.
const maxTrackedIPs = 10_000

// ConnLimiter limits connections per client IP: how fast new ones may open
// (a token bucket) and how many may be open at once. It checks each
// connection as it arrives, before the SSH handshake, so floods are turned
// away before they cost any key exchange work.
type ConnLimiter struct {
	rate     rate.Limit
	burst    int
	maxOpen  int
	limiters *lru.Cache[string, *rate.Limiter]

	mu   sync.Mutex
	open map[string]int // open connections per IP; IPs with none are removed
}

// NewConnLimiter allows each IP perMinute new connections a minute on
// average, up to burst at once, and at most maxOpen open together. A zero
// perMinute or maxOpen turns that limit off.
func NewConnLimiter(perMinute, burst, maxOpen int) *ConnLimiter {
	limiters, _ := lru.New[string, *rate.Limiter](maxTrackedIPs) // errors only for a size <= 0
	r := rate.Inf
	if perMinute > 0 {
		r = rate.Limit(float64(perMinute) / 60)
	}
	return &ConnLimiter{
		rate:     r,
		burst:    burst,
		maxOpen:  maxOpen,
		limiters: limiters,
		open:     map[string]int{},
	}
}

// Accept reports whether a new connection from addr may proceed, and if so
// counts it as open until Release.
func (l *ConnLimiter) Accept(addr net.Addr) bool {
	ip := ipOf(addr)

	l.mu.Lock()
	defer l.mu.Unlock()

	if l.maxOpen > 0 && l.open[ip] >= l.maxOpen {
		log.Warn("refused SSH connection: too many open", "ip", ip, "open", l.open[ip])
		return false
	}
	limiter, ok := l.limiters.Get(ip)
	if !ok {
		limiter = rate.NewLimiter(l.rate, l.burst)
		l.limiters.Add(ip, limiter)
	}
	if !limiter.Allow() {
		log.Warn("refused SSH connection: rate limit", "ip", ip)
		return false
	}
	l.open[ip]++
	return true
}

// Release marks a connection Accept let in as closed.
func (l *ConnLimiter) Release(addr net.Addr) {
	ip := ipOf(addr)

	l.mu.Lock()
	defer l.mu.Unlock()

	if l.open[ip] <= 1 {
		delete(l.open, ip)
		return
	}
	l.open[ip]--
}

// OpenConns returns how many connections from addr's IP are open.
func (l *ConnLimiter) OpenConns(addr net.Addr) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.open[ipOf(addr)]
}

// ipOf returns the IP part of addr, so every port from one host shares a
// limit.
func ipOf(addr net.Addr) string {
	if tcp, ok := addr.(*net.TCPAddr); ok {
		return tcp.IP.String()
	}
	if host, _, err := net.SplitHostPort(addr.String()); err == nil {
		return host
	}
	return addr.String()
}

// withConnLimiter hooks l into the server: refused connections are closed
// before the handshake, and accepted ones are released when they close.
func withConnLimiter(l *ConnLimiter) ssh.Option {
	return func(s *ssh.Server) error {
		s.ConnCallback = func(_ ssh.Context, conn net.Conn) net.Conn {
			if !l.Accept(conn.RemoteAddr()) {
				return nil // the server closes it
			}
			return conn
		}
		s.ConnectionCloseCallback = func(conn net.Conn) {
			l.Release(conn.RemoteAddr())
		}
		return nil
	}
}
