package runner

import (
	"context"
	"fmt"
	"time"

	"underswell/internal/vessel/wire"
)

// Check is one preflight line.
type Check struct {
	Name, Detail string
	OK           bool
}

// preflightHello: the server answers on the configured address with protocol 1, the pinned instance
// id, a token expiry in the future and a clock within 60 s.
func (r *Runner) preflightHello(ctx context.Context) []Check {
	return r.preflightHelloFor(ctx, false)
}

// preflightHelloFor runs the hello checks; with retry, used only at startup after passing local
// checks, the hello request alone is repeated by r.retry, awaiting a credential on 401, and an
// unreadable connection file after a successful hello is one failed check with a fixed detail.
func (r *Runner) preflightHelloFor(ctx context.Context, retry bool) []Check {
	var h wire.HelloReply
	var err error
	if retry {
		h, err = r.retryStartupHello(ctx)
	} else {
		h, err = r.Client.Hello(ctx, r.helloMessage())
	}
	if err != nil {
		return []Check{{"hello at " + r.Cfg.ServerURL, err.Error(), false}}
	}
	k, connOK := r.loadPreflightConn(retry)
	if !connOK {
		return []Check{{"connection state", "connection state unreadable", false}}
	}
	pinOK := r.checkPreflightPin(k.ServerInstanceID, h.ServerInstanceID)
	skew := r.Now().Sub(h.ServerTime)
	checks := []Check{
		{"hello at " + r.Cfg.ServerURL, "protocol " + fmt.Sprint(h.Protocol), h.Protocol == wire.Protocol},
		{"pinned server instance", "answered " + h.ServerInstanceID + ", pinned " + k.ServerInstanceID, pinOK},
		{"token expiry", h.TokenExpiry.UTC().Format(time.RFC3339), h.TokenExpiry.After(r.Now())},
		{"clock skew under 60 s", skew.String(), skew < time.Minute && skew > -time.Minute},
	}
	if r.macPreflight() {
		checks = append(checks, r.credentialMargin(h.TokenExpiry))
	}
	return checks
}

func (r *Runner) loadPreflightConn(startup bool) (Conn, bool) {
	conn, err := r.Cfg.LoadConn()
	return conn, !startup || err == nil
}

func (r *Runner) retryStartupHello(ctx context.Context) (wire.HelloReply, error) {
	msg := r.helloMessage()
	var reply wire.HelloReply
	err := r.retry(ctx, true, func(ctx context.Context) error {
		var err error
		reply, err = r.Client.Hello(ctx, msg)
		return err
	})
	return reply, err
}

func (r *Runner) checkPreflightPin(pinned, answered string) bool {
	pinOK := pinned == "" || pinned == answered
	if !pinOK {
		r.Client.Stop()
	}
	return pinOK
}

func (r *Runner) preflightMount() Check {
	if err := CheckMount(r.MountInfo, r.Cfg.Mount); err != nil {
		return Check{"mount", err.Error(), false}
	}
	return Check{"mount", r.Cfg.Mount.Path, true}
}

func boolErr(ok bool, why string) error {
	if ok {
		return nil
	}
	return fmt.Errorf("%s", why)
}
