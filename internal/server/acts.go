package server

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"underswell/internal/authweb"
	"underswell/internal/did"
	"underswell/internal/storage"
)

// actLines gives the guard of the routes the store of who did what, on the pool of uw_auth.
type actLines struct{ w *storage.ActWriter }

// actsOf is the store of the lines on a pool connected as uw_auth.
func actsOf(pool *pgxpool.Pool) authweb.Acts { return actLines{storage.NewActWriter(pool)} }

func (a actLines) Begin(ctx context.Context, l authweb.Line) (int64, error) {
	return a.w.Begin(ctx, storage.Act(l))
}

func (a actLines) End(ctx context.Context, id int64, r did.Result) error {
	return a.w.End(ctx, storage.ActEnd{ActID: id, Step: did.Work, Result: r})
}
