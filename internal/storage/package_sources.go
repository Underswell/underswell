package storage

import (
	"time"

	"github.com/jackc/pgx/v5"

	"underswell/internal/pkgsource"
)

// Dynamic sandbox slice 2: the package sources on uw_auth. Each write is one statement, so one implicit
// transaction with the triggers that bind it to the first account and write its audit row (migration 020). The
// credential's value never reaches the database.

const (
	sourceColumns = "id::text, name, kind, url, mode, patterns, projects, ca, private_address, ip_literal, enabled, " +
		"credential, credential_set_at, coalesce(credential_set_by::text, ''), revision, created_at"
	sourceInsert = "INSERT INTO package_sources (name, kind, url, mode, patterns, projects, ca, private_address, ip_literal, " +
		"enabled, changed_by, changed_via) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) RETURNING " + sourceColumns
	sourceWhere = " WHERE id = $1 AND revision = $2 AND removed_at IS NULL RETURNING " + sourceColumns
	// A definition that moves the destination (url, ca, private_address, ip_literal) clears the credential in the same
	// statement, so that the definition, the credential and the revision change together or not at all. The new values
	// are $5, $9, $10 and $11.
	sourceMoved  = "(url IS DISTINCT FROM $5 OR ca IS DISTINCT FROM $9 OR private_address IS DISTINCT FROM $10 OR ip_literal IS DISTINCT FROM $11)"
	sourceUpdate = "UPDATE package_sources SET name = $3, kind = $4, url = $5, mode = $6, patterns = $7, projects = $8, ca = $9, " +
		"private_address = $10, ip_literal = $11, enabled = $12, " +
		"credential = CASE WHEN " + sourceMoved + " THEN 'none' ELSE credential END, " +
		"credential_set_at = CASE WHEN " + sourceMoved + " THEN NULL ELSE credential_set_at END, " +
		"credential_set_by = CASE WHEN " + sourceMoved + " THEN NULL ELSE credential_set_by END, " +
		"changed_by = $13, changed_via = $14" + sourceWhere
	sourceCredential = "UPDATE package_sources SET credential = $3, " +
		"credential_set_at = CASE WHEN $3 = 'none' THEN NULL ELSE clock_timestamp() END, " +
		"credential_set_by = CASE WHEN $3 = 'none' THEN NULL ELSE $4::uuid END, changed_by = $4, changed_via = $5" + sourceWhere
	sourceRemove = "UPDATE package_sources SET removed_at = clock_timestamp(), credential = 'none', credential_set_at = NULL, " +
		"credential_set_by = NULL, changed_by = $3, changed_via = $4" + sourceWhere
	sourceList = "SELECT " + sourceColumns + " FROM package_sources WHERE removed_at IS NULL ORDER BY name"
)

// scanSource reads one row of sourceColumns.
func scanSource(row pgx.Row) (pkgsource.Stored, error) {
	var s pkgsource.Stored
	var at *time.Time
	err := row.Scan(&s.ID, &s.Name, &s.Kind, &s.URL, &s.Mode, &s.Patterns, &s.Projects, &s.CA, &s.PrivateAddress,
		&s.IPLiteral, &s.Enabled, &s.Credential, &at, &s.CredentialSetBy, &s.Revision, &s.CreatedAt)
	if at != nil {
		s.CredentialSetAt = *at
	}
	return s, err
}
