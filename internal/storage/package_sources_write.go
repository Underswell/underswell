package storage

import (
	"context"

	"underswell/internal/pkgsource"
)

// AddSource stores a new source; its credential starts as none.
func (s *AuthStore) AddSource(ctx context.Context, src pkgsource.Source, by pkgsource.Actor) (pkgsource.Stored, error) {
	got, err := scanSource(s.pool.QueryRow(ctx, sourceInsert, src.Name, src.Kind, src.URL, src.Mode, texts(src.Patterns),
		texts(src.Projects), src.CA, src.PrivateAddress, src.IPLiteral, src.Enabled, by.AccountID, by.Via))
	if err != nil {
		return pkgsource.Stored{}, sourceError("add package source", err)
	}
	return got, nil
}

// SetSource replaces the definition of the source id at revision.
func (s *AuthStore) SetSource(ctx context.Context, id string, revision int64, src pkgsource.Source, by pkgsource.Actor) (pkgsource.Stored, error) {
	got, err := scanSource(s.pool.QueryRow(ctx, sourceUpdate, id, revision, src.Name, src.Kind, src.URL, src.Mode,
		texts(src.Patterns), texts(src.Projects), src.CA, src.PrivateAddress, src.IPLiteral, src.Enabled, by.AccountID, by.Via))
	if err != nil {
		return pkgsource.Stored{}, sourceError("set package source", err)
	}
	return got, nil
}

// SetSourceCredential records the kind of the source's credential (none clears it); the value is never here.
func (s *AuthStore) SetSourceCredential(ctx context.Context, id string, revision int64, kind string, by pkgsource.Actor) (pkgsource.Stored, error) {
	got, err := scanSource(s.pool.QueryRow(ctx, sourceCredential, id, revision, kind, by.AccountID, by.Via))
	if err != nil {
		return pkgsource.Stored{}, sourceError("set package source credential", err)
	}
	return got, nil
}

// RemoveSource ends the source id at revision; the row and its audit stay.
func (s *AuthStore) RemoveSource(ctx context.Context, id string, revision int64, by pkgsource.Actor) (pkgsource.Stored, error) {
	got, err := scanSource(s.pool.QueryRow(ctx, sourceRemove, id, revision, by.AccountID, by.Via))
	if err != nil {
		return pkgsource.Stored{}, sourceError("remove package source", err)
	}
	return got, nil
}

// PackageSources lists the live sources by name.
func (s *AuthStore) PackageSources(ctx context.Context) ([]pkgsource.Stored, error) {
	rows, err := s.pool.Query(ctx, sourceList)
	if err != nil {
		return nil, sourceError("list package sources", err)
	}
	defer rows.Close()
	var out []pkgsource.Stored
	for rows.Next() {
		got, err := scanSource(rows)
		if err != nil {
			return nil, sourceError("list package sources", err)
		}
		out = append(out, got)
	}
	return out, rows.Err()
}

var _ pkgsource.Store = (*AuthStore)(nil)
