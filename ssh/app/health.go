package app

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"time"
)

// HealthCheck connects to the SSH server at addr and returns an error unless
// it sends its SSH version line within timeout. That proves the server is
// accepting and answering connections, not just that the port is open. It
// backs `grubrun-ssh healthcheck`, which Docker runs because the distroless
// image has no shell or nc. It hangs up before the handshake, which is all
// the server sees of it.
func HealthCheck(addr string, timeout time.Duration) error {
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return err
	}
	defer conn.Close()

	if err := conn.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		return err
	}
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return fmt.Errorf("no SSH version line from %s: %w", addr, err)
	}
	if !strings.HasPrefix(line, "SSH-2.0-") {
		return fmt.Errorf("unexpected greeting from %s: %q", addr, strings.TrimSpace(line))
	}
	return nil
}
