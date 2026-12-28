package runner

import (
	"context"
	"net/http"
	"time"

	"underswell/internal/vessel/wire"
)

// Client timeouts (section 2.5): heartbeat 15 s, result 120 s, the others 30 s; a claim waits its own
// wait plus 10 s.
const (
	callTimeout      = 30 * time.Second
	heartbeatTimeout = 15 * time.Second
	resultTimeout    = 120 * time.Second
)

func (c *Client) post(ctx context.Context, path string, in, out any, timeout time.Duration) (int, error) {
	b, err := wire.Encode(in)
	if err != nil {
		return 0, err
	}
	code, body, err := c.call(ctx, http.MethodPost, path, b, timeout)
	if err != nil || code == http.StatusNoContent {
		return code, err
	}
	return code, wire.Decode(body, out)
}

// Hello announces the runner and reads the server's view of it.
func (c *Client) Hello(ctx context.Context, h wire.Hello) (wire.HelloReply, error) {
	var r wire.HelloReply
	_, err := c.post(ctx, "hello", h, &r, callTimeout)
	return r, err
}

// Claim asks for work; nil with no error is a 204 (nothing assignable).
func (c *Client) Claim(ctx context.Context, cl wire.Claim) (*wire.Execution, error) {
	var x wire.Execution
	code, err := c.post(ctx, "claim", cl, &x, time.Duration(cl.WaitSeconds+10)*time.Second)
	if err != nil || code == http.StatusNoContent {
		return nil, err
	}
	return &x, nil
}

// Input reads one input's bytes.
func (c *Client) Input(ctx context.Context, execID, name string) ([]byte, error) {
	_, b, err := c.call(ctx, http.MethodGet, "executions/"+execID+"/inputs/"+name, nil, resultTimeout)
	return b, err
}

// Heartbeat reports progress and reads a cancel request or a server settlement.
func (c *Client) Heartbeat(ctx context.Context, execID string, h wire.Heartbeat) (wire.HeartbeatReply, error) {
	var r wire.HeartbeatReply
	_, err := c.post(ctx, "executions/"+execID+"/heartbeat", h, &r, heartbeatTimeout)
	return r, err
}

// Deliver sends the sealed result and the artifacts; the answer is the ack.
func (c *Client) Deliver(ctx context.Context, execID string, d wire.Delivery) (wire.Ack, error) {
	var a wire.Ack
	_, err := c.post(ctx, "executions/"+execID+"/result", d, &a, resultTimeout)
	return a, err
}
