package prep

import (
	"context"
	"errors"
	"net"
	"strings"
	"syscall"
	"time"
)

// classed is an error that carries the class of a failure; nothing else of it is kept.
type classed string

func (c classed) Error() string { return "probe: " + string(c) }

// timedOut is true when the probe's own bound passed or the failure is a timeout of the network.
func timedOut(ctx context.Context, err error) bool {
	var ne net.Error
	return ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout())
}

// connectClass is the class of a CONNECT the proxy refused, by the reason its body gives (proxy.go): a name that does
// not resolve is dns, an address that does not answer is refused, any other denial is the proxy's.
func connectClass(body string) classed {
	switch {
	case strings.Contains(body, "resolve-failed"):
		return "dns"
	case strings.Contains(body, "dial-failed"):
		return "refused"
	}
	return "proxy_denied"
}

// proxyDials is how many times the proxy is dialled while it starts, proxyPause apart (variables, so that the wait can be shortened).
var (
	proxyDials = 17
	proxyPause = 300 * time.Millisecond
)

func dialProbeProxy(ctx context.Context, proxy string) (net.Conn, error) {
	var err error
	for i := 0; i < proxyDials; i++ {
		var c net.Conn
		if c, err = (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", proxy); err == nil {
			return c, nil
		}
		if !errors.Is(err, syscall.ECONNREFUSED) || ctx.Err() != nil {
			break
		}
		time.Sleep(proxyPause)
	}
	return nil, map[bool]classed{true: "timeout", false: "other"}[timedOut(ctx, err)]
}
