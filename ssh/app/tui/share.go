package tui

import (
	"net"
	"net/url"
	"strings"
)

// ShareLinks says where other people can join a run. Either field may be
// empty, in which case that hint is not shown.
type ShareLinks struct {
	// SSHAddr is the public host:port of this SSH server, or just a host
	// when it listens on port 22.
	SSHAddr string
	// WebURL is the public base URL of the web client.
	WebURL string
}

// sshCommand returns the command to connect to the SSH server, e.g.
// "ssh -p 23234 grubrun.example.com", or "" if no address is configured.
func (l ShareLinks) sshCommand() string {
	addr := strings.TrimSpace(l.SSHAddr)
	if addr == "" {
		return ""
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		// No port given: plain ssh to the host.
		return "ssh " + addr
	}
	if strings.Contains(host, ":") {
		// ssh takes IPv6 literals without brackets.
		host = strings.Trim(host, "[]")
	}
	if port == "22" || port == "" {
		return "ssh " + host
	}
	return "ssh -p " + port + " " + host
}

// webRunURL returns the web client's page for a run, or "" if no web URL is
// configured. The path matches the web client's /order/:orderId route.
func (l ShareLinks) webRunURL(orderID string) string {
	base := strings.TrimRight(strings.TrimSpace(l.WebURL), "/")
	if base == "" {
		return ""
	}
	return base + "/order/" + url.PathEscape(orderID)
}
