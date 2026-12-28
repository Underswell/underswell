// Package listener is the server's runner listener: its own ServeMux, guard and http.Server, never
// authweb.NewHandler. Only /vessel/v1/ routes, runner tokens only, a Host allow-list of its own
// address; every other path is 404.
package listener

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"underswell/internal/vessel/runnertoken"
	"underswell/internal/vessel/wire"
)

// Store is the listener's port on uw_engine (storage.VesselStore). Every call is for one runner's
// own executions; another runner's is vesselstate.ErrNotFound.
type Store interface {
	Instance(ctx context.Context) (string, error)
	Report(ctx context.Context, runnerID string, hello []byte) error
	Outstanding(ctx context.Context, runnerID string) (*wire.Outstanding, error)
	Claim(ctx context.Context, runnerID, claimID string, maxTimeout int) (wire.Execution, bool, error)
	Heartbeat(ctx context.Context, runnerID, executionID, phase string) (bool, string, error)
	Input(ctx context.Context, runnerID, executionID, name string) ([]byte, error)
	Deliver(ctx context.Context, runnerID, executionID string, d wire.Delivery) (wire.Ack, error)
}

// Checker authenticates a runner bearer (runnertoken.Checker, on uw_auth).
type Checker interface {
	Check(ctx context.Context, token string) (runnertoken.Runner, error)
}

// Config is the listener's ports, its own address (the Host allow-list) and its log. Poll is how
// often a claim repeats its statements while it waits (1 s when zero). Contacts, when not nil, gets
// each runner's last call after its token check passes.
type Config struct {
	Store    Store
	Tokens   Checker
	Host     string
	Log      *slog.Logger
	Poll     time.Duration
	Contacts *Contacts
}

type listener struct{ Config }

func (c Config) check() error {
	if c.Store == nil || c.Tokens == nil || c.Host == "" || c.Log == nil {
		return errors.New("vessel listener: a nil port, no host or no log")
	}
	return nil
}
