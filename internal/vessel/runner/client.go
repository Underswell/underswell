package runner

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"underswell/internal/vessel/wire"
)

// Client calls the runner listener of one connection; it never follows a redirect.
type Client struct {
	base, token string
	hc          *http.Client
	stopped     bool
}

// NewClient is a client for base (http://127.0.0.1:7422) with the runner token.
func NewClient(base, token string) *Client {
	return &Client{base: base, token: token, hc: &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// Stop makes every later request fail with ErrStopped, before any byte is sent.
func (c *Client) Stop() { c.stopped = true }

// call sends one request with its own timeout; a transport error or a 5xx is returned for a retry.
func (c *Client) call(ctx context.Context, method, path string, body []byte, timeout time.Duration) (int, []byte, error) {
	if c.stopped {
		return 0, nil, ErrStopped
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, c.base+wire.PathPrefix+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.hc.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, wire.MaxInputBytes+1))
	switch {
	case err != nil:
		return 0, nil, err
	case resp.StatusCode == http.StatusUnauthorized:
		return 0, nil, ErrUnauthorized
	case resp.StatusCode >= 500:
		return 0, nil, fmt.Errorf("runner: server answered %d", resp.StatusCode)
	case resp.StatusCode >= 300:
		return 0, nil, &HTTPError{resp.StatusCode, string(b)}
	}
	return resp.StatusCode, b, nil
}
