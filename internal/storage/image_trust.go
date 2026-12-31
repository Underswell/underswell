package storage

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"underswell/internal/imagetrust"
)

// Plan UT1 (design addendum 3.4): the image trust settings on uw_auth. Each write is one statement, so one implicit
// transaction with the triggers that bind it to a live account and write its audit row (migration 021).

const (
	trustColumns = "id::text, host, level, reason, revision, changed_by::text, set_at, created_at, changed_via"
	trustInsert  = "INSERT INTO image_trust (host, level, reason, changed_by, changed_via) VALUES ($1, $2, $3, $4, $5) RETURNING " + trustColumns
	trustWhere   = " WHERE id = $1 AND revision = $2 AND removed_at IS NULL RETURNING " + trustColumns
	trustUpdate  = "UPDATE image_trust SET level = $3, reason = $4, changed_by = $5, changed_via = $6" + trustWhere
	trustRemove  = "UPDATE image_trust SET removed_at = clock_timestamp(), changed_by = $3, changed_via = $4" + trustWhere
	trustList    = "SELECT " + trustColumns + " FROM image_trust WHERE removed_at IS NULL ORDER BY host"
)

// scanTrust reads one row of trustColumns.
func scanTrust(row pgx.Row) (imagetrust.Setting, error) {
	var s imagetrust.Setting
	err := row.Scan(&s.ID, &s.Host, &s.Level, &s.Reason, &s.Revision, &s.SetBy, &s.SetAt, &s.CreatedAt, &s.SetVia)
	return s, err
}

// trustError maps a write's error: no row is a moved or removed setting; the one live setting per host; a refusal
// of a check or of the bind (UW010). Any other error is a port failure.
func trustError(what string, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%s: %w", what, imagetrust.ErrMoved)
	}
	switch code, constraint := pgErrorCode(err); {
	case code == "23505" && constraint == "image_trust_one_host":
		return fmt.Errorf("%s: %w", what, imagetrust.ErrHost)
	case code == "UW010" || code == "23514" || code == "23503" || code == "22P02" || code == "23502":
		return fmt.Errorf("%s: %w: %s", what, imagetrust.ErrRefused, pgMessage(err))
	}
	return fmt.Errorf("%s: %w", what, err)
}
