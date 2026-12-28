package authweb

import (
	"fmt"
	"net"
)

// Listen listens on a literal loopback address only: no wildcard, no name.
func Listen(addr string) (net.Listener, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("authweb: listen address: %w", err)
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return nil, fmt.Errorf("authweb: %q is not a literal loopback address", addr)
	}
	return net.Listen("tcp", addr)
}
