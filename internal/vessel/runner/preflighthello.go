package runner

import (
	"context"
	"errors"
	"fmt"
	"time"

	"underswell/internal/vessel/record"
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
	st, _, err := r.readSlot(ctx)
	if err != nil {
		return []Check{{"pinned server instance", err.Error(), false}}
	}
	return r.preflightHelloFor(ctx, st, false)
}

// preflightHelloFor runs the hello checks for the slot the caller has read; with retry, used only at startup after passing local
// checks, the hello request alone is repeated by r.retry, awaiting a credential on 401. A refusal
// of readPin sends nothing and is one failed check.
func (r *Runner) preflightHelloFor(ctx context.Context, st record.State, retry bool) []Check {
	p, err := r.readPin(ctx, st)
	if errors.Is(err, ErrPinUnread) {
		return []Check{{"connection state", "connection state unreadable", false}}
	}
	if err != nil {
		return []Check{{"pinned server instance", err.Error(), false}}
	}
	var h wire.HelloReply
	if retry {
		h, err = r.retryStartupHello(ctx, p)
	} else {
		h, err = r.ask(ctx, p, r.helloMessage())
	}
	pinOK := !errors.Is(err, ErrPinMismatch)
	if pinOK && err != nil {
		return []Check{{"hello at " + r.Cfg.ServerURL, err.Error(), false}}
	}
	skew := r.Now().Sub(h.ServerTime)
	checks := []Check{
		{"hello at " + r.Cfg.ServerURL, "protocol " + fmt.Sprint(h.Protocol), h.Protocol == wire.Protocol},
		{"pinned server instance", "answered " + h.ServerInstanceID + ", pinned " + p.instance, pinOK},
		{"token expiry", h.TokenExpiry.UTC().Format(time.RFC3339), h.TokenExpiry.After(r.Now())},
		{"clock skew under 60 s", skew.String(), skew < time.Minute && skew > -time.Minute},
	}
	if r.macPreflight() {
		checks = append(checks, r.credentialMargin(h.TokenExpiry))
	}
	return checks
}

func (r *Runner) retryStartupHello(ctx context.Context, p pin) (wire.HelloReply, error) {
	msg := r.helloMessage()
	var reply wire.HelloReply
	err := r.retry(ctx, true, func(ctx context.Context) error {
		var err error
		reply, err = r.ask(ctx, p, msg)
		return err
	})
	return reply, err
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
