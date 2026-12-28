package storage

import (
	"context"

	"underswell/internal/imagetrust"
)

// Trust stores the first setting of a host.
func (s *AuthStore) Trust(ctx context.Context, host, level, reason string, by imagetrust.Actor) (imagetrust.Setting, error) {
	got, err := scanTrust(s.pool.QueryRow(ctx, trustInsert, host, level, reason, by.AccountID, by.Via))
	if err != nil {
		return imagetrust.Setting{}, trustError("trust image host", err)
	}
	return got, nil
}

// ChangeTrust replaces the level and the reason of the setting id at revision.
func (s *AuthStore) ChangeTrust(ctx context.Context, id string, revision int64, level, reason string, by imagetrust.Actor) (imagetrust.Setting, error) {
	got, err := scanTrust(s.pool.QueryRow(ctx, trustUpdate, id, revision, level, reason, by.AccountID, by.Via))
	if err != nil {
		return imagetrust.Setting{}, trustError("change image trust", err)
	}
	return got, nil
}

// Untrust ends the setting id at revision; the row and its audit stay.
func (s *AuthStore) Untrust(ctx context.Context, id string, revision int64, by imagetrust.Actor) (imagetrust.Setting, error) {
	got, err := scanTrust(s.pool.QueryRow(ctx, trustRemove, id, revision, by.AccountID, by.Via))
	if err != nil {
		return imagetrust.Setting{}, trustError("untrust image host", err)
	}
	return got, nil
}

// TrustSettings lists the live settings by host.
func (s *AuthStore) TrustSettings(ctx context.Context) ([]imagetrust.Setting, error) {
	rows, err := s.pool.Query(ctx, trustList)
	if err != nil {
		return nil, trustError("list image trust", err)
	}
	defer rows.Close()
	var out []imagetrust.Setting
	for rows.Next() {
		got, err := scanTrust(rows)
		if err != nil {
			return nil, trustError("list image trust", err)
		}
		out = append(out, got)
	}
	return out, rows.Err()
}

var _ imagetrust.Store = (*AuthStore)(nil)
