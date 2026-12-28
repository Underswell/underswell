package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"underswell/internal/models"
)

// The verifier's model check reads the revision an attempt's task binds, as uw_reader, through 014's
// view.

// ErrBoundRevisionMissing: the task binds a revision that 014's view does not show with the task's
// digest; the model check cannot judge the attempt, and no verdict is written.
var ErrBoundRevisionMissing = errors.New("the task binds a revision that is not stored with its digest")

// entryKeys are the five keys of a stored entry.
var entryKeys = []string{"runtime", "product", "role", "model", "effort"}

// decodeEntries decodes a revision's entries strictly: a list of objects of exactly the five string keys.
func decodeEntries(text string) ([]models.Entry, error) {
	var objects []map[string]string
	if err := json.Unmarshal([]byte(text), &objects); err != nil {
		return nil, fmt.Errorf("the entries do not decode: %w", err)
	}
	out := make([]models.Entry, 0, len(objects))
	for i, o := range objects {
		for _, k := range entryKeys {
			if _, ok := o[k]; !ok || len(o) != len(entryKeys) {
				return nil, fmt.Errorf("entry %d is not an object of the five keys", i+1)
			}
		}
		out = append(out, models.Entry{Runtime: o["runtime"], Product: o["product"], Role: o["role"], Model: o["model"], Effort: o["effort"]})
	}
	return out, nil
}

// BoundAssignment reads the revision a task binds: its id, its digest and its entries, the task row
// joined with 014's view on id and digest. A task that binds none is (0, "", nil, nil); a bound task
// whose revision does not join is ErrBoundRevisionMissing; an unknown id, a malformed one included,
// is ErrTaskNotFound.
func (r *SettledReader) BoundAssignment(ctx context.Context, taskID string) (int64, string, []models.Entry, error) {
	var id *int64
	var digest, entries *string
	err := r.pool.QueryRow(ctx, "SELECT t.model_assignment_id, t.model_assignment_digest, v.entries::text"+
		" FROM tasks t LEFT JOIN settled_model_assignment_revisions v"+
		" ON v.id = t.model_assignment_id AND v.digest = t.model_assignment_digest"+
		" WHERE t.id::text = $1", taskID).Scan(&id, &digest, &entries)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return 0, "", nil, ErrTaskNotFound
	case err != nil:
		return 0, "", nil, fmt.Errorf("read the task's model binding: %w", err)
	case id == nil:
		return 0, "", nil, nil
	case digest == nil || entries == nil:
		return 0, "", nil, fmt.Errorf("task %s, revision %d: %w", taskID, *id, ErrBoundRevisionMissing)
	}
	list, err := decodeEntries(*entries)
	if err != nil {
		return 0, "", nil, fmt.Errorf("task %s, revision %d: %w", taskID, *id, err)
	}
	return *id, *digest, list, nil
}
