package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jackc/pgx/v5"

	"underswell/internal/models"
)

// The model assignment's revisions. Each is one append-only row, written through one port as
// uw_ledger.

var (
	// ErrAssignmentMoved: the revision does not replace the latest revision, or the account is not
	// a live one; nothing was stored.
	ErrAssignmentMoved = errors.New("the model assignment moved: the revision does not replace its latest revision")
	// ErrAssignmentRefused: the revision breaks a check of the catalog or of the table; nothing was
	// stored.
	ErrAssignmentRefused = errors.New("model assignment revision refused")
)

// The raise texts of 012's bind trigger (UW011) that mean moved. Its other two, the canonical form
// and the digest, mean that this writer built a wrong text: those are refused, never moved.
const (
	notOwnerText  = "the account is not the owner account"
	notLatestText = "the revision does not replace the latest revision"
)

// AssignmentRevision is one revision to store. PrevID is the revision it replaces, 0 for the first.
type AssignmentRevision struct {
	PrevID            int64
	Entries           []models.Entry
	AccountID, Reason string
	General           string        // the model the person chose for everything, "" when not said
	Unit              *models.Entry // the unit's own choice (no product, role), in use while none is stored
}

// AssignmentWriter is the one port that writes revisions (uw_ledger): one INSERT, so one implicit
// transaction with the trigger that binds it. It reads nothing back: uw_ledger has INSERT only.
type AssignmentWriter struct{ pool *pgxpool.Pool }

// NewAssignmentWriterOf is the revision write port over the API's uw_ledger pool.
func NewAssignmentWriterOf(d *DecisionDB) *AssignmentWriter { return &AssignmentWriter{pool: d.pool} }

// assignmentError maps the insert's error, UW011 by its raise text.
func assignmentError(err error) error {
	if err == nil {
		return nil
	}
	switch sqlState, constraint := pgErrorCode(err); {
	case sqlState == "UW011" && (pgMessage(err) == notOwnerText || pgMessage(err) == notLatestText),
		sqlState == "23505" && (constraint == "model_assignment_revisions_one_successor" || constraint == "model_assignment_revisions_one_first"):
		return fmt.Errorf("%w: %v", ErrAssignmentMoved, pgMessage(err))
	case sqlState == "UW011" || sqlState == "UW038" || sqlState == "23514" || sqlState == "23503" || sqlState == "22P02":
		return fmt.Errorf("%w: %v", ErrAssignmentRefused, pgMessage(err))
	}
	return fmt.Errorf("store model assignment: %w", err)
}

// assignmentText is the canonical text of the entries: sorted by product, then role, in byte order,
// each an object of the five keys, which json.Marshal writes sorted. models.Digest hashes this text.
func assignmentText(entries []models.Entry) (string, error) {
	sorted := append([]models.Entry(nil), entries...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Product != sorted[j].Product {
			return sorted[i].Product < sorted[j].Product
		}
		return sorted[i].Role < sorted[j].Role
	})
	objects := make([]map[string]string, len(sorted))
	for i, e := range sorted {
		objects[i] = map[string]string{"effort": e.Effort, "model": e.Model, "product": e.Product, "role": e.Role, "runtime": e.Runtime}
	}
	b, err := json.Marshal(objects)
	return string(b), err
}

// Store checks r against the product set's keys in Go, then stores it with the digest of
// models.Digest, or gives ErrAssignmentMoved or ErrAssignmentRefused. The trigger checks again.
func (w *AssignmentWriter) Store(ctx context.Context, r AssignmentRevision, keys []models.Key) error {
	before, err := w.entriesOf(ctx, r.PrevID)
	if err != nil {
		return err
	}
	unit := ""
	if r.PrevID == 0 && r.Unit != nil { // the first save carries the unit's choice
		before = models.EveryKey(*r.Unit, keys)
		b, _ := json.Marshal(map[string]string{"runtime": r.Unit.Runtime, "model": r.Unit.Model, "effort": r.Unit.Effort})
		unit = string(b)
	}
	if err := models.ValidateAssignment(r.Entries, keys, before...); err != nil {
		return fmt.Errorf("%w: %v", ErrAssignmentRefused, err)
	}
	text, err := assignmentText(r.Entries)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrAssignmentRefused, err)
	}
	var prev *int64
	if r.PrevID != 0 {
		prev = &r.PrevID
	}
	err = pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('uw.unit_choice', $1, true)", unit); err != nil {
			return err
		}
		_, err := tx.Exec(ctx,
			"INSERT INTO model_assignment_revisions (prev_id, entries, digest, account_id, reason, general) VALUES ($1, $2::jsonb, $3, $4, $5, NULLIF($6, ''))",
			prev, text, models.Digest(r.Entries), r.AccountID, r.Reason, r.General)
		return err
	})
	return assignmentError(err)
}

// entriesOf is the entries of revision id, none for 0 or for an id with no revision.
func (w *AssignmentWriter) entriesOf(ctx context.Context, id int64) ([]models.Entry, error) {
	var entries []models.Entry
	if id == 0 {
		return nil, nil
	}
	err := w.pool.QueryRow(ctx, "SELECT entries FROM model_assignment_revisions WHERE id = $1", id).Scan(&entries)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("read the revision before: %w", err)
	}
	return entries, nil
}
