package proxy

import (
	"context"
	"net"
	"time"
)

// dial opens the connection to one address:port, within timeout.
func (x *exceptions) dial(ctx context.Context, timeout time.Duration, address string) (net.Conn, error) {
	if x.dialer != nil {
		return x.dialer(ctx, "tcp", address)
	}
	d := net.Dialer{Timeout: timeout}
	return d.DialContext(ctx, "tcp", address)
}
