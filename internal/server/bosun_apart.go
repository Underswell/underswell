package server

// Bosun is free and closed, and its code is not in this repository. Built from here, the server never makes one.

import (
	"context"
	"io"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"underswell/internal/api"
	"underswell/internal/authweb"
	"underswell/internal/engine"
	"underswell/internal/product"
	"underswell/internal/sandbox"
	"underswell/internal/storage"
)

type bosun struct{}

func (*bosun) wake() {}

func (*bosun) lookedAt() (time.Time, bool) { return time.Time{}, false }

func (*bosun) mount(routes []authweb.Route, _ *api.Console, _ Project, _ *slog.Logger) []authweb.Route {
	return routes
}

func (*bosun) start(context.Context) (func(), error) { return func() {}, nil }

type bosunServer struct {
	o        Options
	runs     context.Context
	reads    *storage.ReaderDB
	ledger   *storage.DecisionDB
	engine   *pgxpool.Pool
	auth     *pgxpool.Pool
	eng      *engine.Engine
	dynamic  *engine.Dynamic
	checker  sandbox.MountChecker
	products product.Set
	projects any
	log      *slog.Logger
	out      io.Writer
}

func (bosunServer) make() (*bosun, error) { return nil, nil }
