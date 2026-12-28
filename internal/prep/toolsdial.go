package prep

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"time"
)

// readyWait is how long the fetcher waits for the tools proxy to accept a connection, and dialProxy is how it dials
// (variables only so that a proof can shorten the wait and hang the dial).
var (
	readyWait = 5 * time.Second
	dialProxy = (&net.Dialer{}).DialContext
)

// waitDial waits up to readyWait for addr to accept a connection: the wait is one timed context, so a dial that hangs
// ends with it.
func waitDial(ctx context.Context, addr string) error {
	ctx, cancel := context.WithTimeout(ctx, readyWait)
	defer cancel()
	for {
		c, err := dialProxy(ctx, "tcp", addr)
		if err == nil {
			return c.Close()
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// clientVia is an HTTP client whose every request goes through the proxy at addr; its time is its context's.
func clientVia(addr string) *http.Client {
	u, _ := url.Parse("http://" + addr)
	return &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(u)}}
}
