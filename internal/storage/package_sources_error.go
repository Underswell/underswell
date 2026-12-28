package storage

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"underswell/internal/pkgsource"
)

// sourceError maps a write's error: no row is a moved or removed source; the one live name; a refusal of a
// check or of the bind (UW010). Any other error is a port failure.
func sourceError(what string, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%s: %w", what, pkgsource.ErrMoved)
	}
	switch code, constraint := pgErrorCode(err); {
	case code == "23505" && constraint == "package_sources_one_name":
		return fmt.Errorf("%s: %w", what, pkgsource.ErrName)
	case code == "UW010" || code == "23514" || code == "23503" || code == "22P02" || code == "23502":
		return fmt.Errorf("%s: %w: %s", what, pkgsource.ErrRefused, pgMessage(err))
	}
	return fmt.Errorf("%s: %w", what, err)
}

// texts is never nil: a nil slice would be stored as NULL.
func texts(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}
