package storage

// Who did what (users design v3, section 6; migration 035): the writer of the acts and of their results, as uw_auth.
// Rows are only added, and the database writes their time and their names.

import (
	"context"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"underswell/internal/did"
)

// ActStore is what writes a line: a pool, or the transaction of the work itself, so that the line and the work are
// stored together or not at all.
type ActStore interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Act is what is known when an act begins. ActorID is the account, set exactly when Via is session, bearer or sign_in.
type Act struct {
	ActorID, Via, TokenID, Act, Place string
}

// ActEnd is one result of an act: Step is did.Work or did.Mail.
type ActEnd struct {
	ActID int64
	Step  string
	did.Result
}

// actLimit is the time of the first write of an act; a variable, so that it can be made small.
var actLimit = 5 * time.Second

// textMax is the most characters a path, a thing's id and a thing's name hold.
const textMax = 200

// shortened cuts a text to textMax characters: a long name must not take the act's own transaction with it.
func shortened(s string) string {
	if utf8.RuneCountInString(s) <= textMax {
		return s
	}
	return string([]rune(s)[:textMax])
}

// InsertAct adds the line of an act and returns its id.
func InsertAct(ctx context.Context, q ActStore, a Act) (int64, error) {
	var id int64
	err := q.QueryRow(ctx, `INSERT INTO acts (actor_id, via, token_id, act, place)
		VALUES (NULLIF($1, '')::uuid, $2, NULLIF($3, ''), $4, $5) RETURNING id`,
		a.ActorID, a.Via, a.TokenID, a.Act, shortened(a.Place)).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("add the act: %w", err)
	}
	return id, nil
}

// InsertActEnd adds one result to an act.
func InsertActEnd(ctx context.Context, q ActStore, e ActEnd) error {
	_, err := q.Exec(ctx, `INSERT INTO act_results (act_id, step, did, outcome, subject_id, thing_kind, thing_id, thing, about)
		VALUES ($1, $2, $3, $4, NULLIF($5, '')::uuid, $6, $7, $8, $9)`,
		e.ActID, e.Step, e.Did, e.Outcome, e.SubjectID, e.Thing.Kind, shortened(e.Thing.ID), shortened(e.Thing.Name), e.About)
	if err != nil {
		return fmt.Errorf("add the act's result: %w", err)
	}
	return nil
}

// ActWriter writes the lines of a caller that has no transaction of its own (uw_auth).
type ActWriter struct{ pool *pgxpool.Pool }

func NewActWriter(pool *pgxpool.Pool) *ActWriter { return &ActWriter{pool: pool} }

// BeginActWithin is the context of the first write of an act, and of a transaction that stores the line with its own
// work: its own time, the wait for a connection included, so that a record that does not answer holds nobody.
func BeginActWithin(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, actLimit)
}

// Begin adds the line of an act before the work runs.
func (w *ActWriter) Begin(ctx context.Context, a Act) (int64, error) {
	ctx, cancel := BeginActWithin(ctx)
	defer cancel()
	return InsertAct(ctx, w.pool, a)
}

// End adds one result of an act.
func (w *ActWriter) End(ctx context.Context, e ActEnd) error { return InsertActEnd(ctx, w.pool, e) }

// Acts is the writer of the acts on this store's pool, for the machine's commands.
func (s *AuthStore) Acts() *ActWriter { return NewActWriter(s.pool) }
