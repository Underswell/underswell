package prep

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"time"
)

// probeBound is the longest the client waits for the index.
const probeBound = 30 * time.Second

// Probe fetches the request's URL through its proxy and answers in the closed fields. A source's own CA, when it has
// one, is the only root; otherwise the system's. A file it rendered and cannot read back whole refuses the probe. The client follows no redirect, reads no body and sends one GET.
func Probe(ctx context.Context, q ProbeRequest, root string) ProbeResult {
	if err := q.Check(); err != nil {
		return ProbeResult{Class: "other"}
	}
	caFile, authFile, err := writeProbeFiles(root, q)
	if err != nil {
		return ProbeResult{Class: "other"}
	}
	pool, class := probeRoots(q, caFile)
	if class != "" {
		return ProbeResult{Class: class}
	}
	auth, class := probeAuthorization(q, authFile)
	if class != "" {
		return ProbeResult{Class: class}
	}
	ctx, cancel := context.WithTimeout(ctx, probeBound)
	defer cancel()
	u, _ := url.Parse(q.URL)
	tr := &http.Transport{DisableKeepAlives: true, DialTLSContext: func(c context.Context, _, addr string) (net.Conn, error) {
		return tunnel(c, q.proxy(), addr, pool)
	}}
	defer tr.CloseIdleConnections()
	cl := &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return ProbeResult{Class: "other"}
	}
	req.Header.Set("User-Agent", "underswell-probe")
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	resp, err := cl.Do(req)
	if err != nil {
		var c classed
		switch {
		case errors.As(err, &c):
			return ProbeResult{Class: string(c)}
		case timedOut(ctx, err):
			return ProbeResult{Class: "timeout"}
		}
		return ProbeResult{Class: "other"}
	}
	resp.Body.Close()
	return ProbeResult{Reached: true, Status: resp.StatusCode}
}
