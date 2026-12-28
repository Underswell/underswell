package storage

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"underswell/internal/evidence"
)

// preparedByKeySQL selects the newest entry of a key whose volume is exactly a generation of the project: the prefix and 32
// lowercase hex digits, applied before LIMIT 1, so that an older-form volume or a longer project name never shadows it.
const preparedByKeySQL = "SELECT payload::text FROM settled_ledger WHERE kind = $1 AND payload->>'key' = $2 " +
	"AND length(payload->>'volume') = length($3::text) + 32 AND starts_with(payload->>'volume', $3::text) " +
	"AND right(payload->>'volume', 32) ~ '^[0-9a-f]{32}$' " +
	"ORDER BY recorded_at DESC, attempt_id DESC, sequence DESC LIMIT 1"

// PreparedByKey is the engine's reuse port (engine.Reuse through engine.ReuseFrom): the newest dependency-preparation entry
// of a settled attempt for key whose volume is exactly prefix and 32 lowercase hex digits, read as uw_reader from
// settled_ledger (no new grant). None is false and no error; a payload that does not decode, or of another key or volume
// shape, is an error, never a record.
func (r *SettledReader) PreparedByKey(ctx context.Context, key, prefix string) (evidence.DependencyPreparation, bool, error) {
	var payload string
	err := r.pool.QueryRow(ctx, preparedByKeySQL, evidence.KindDependencyPreparation, key, prefix).Scan(&payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return evidence.DependencyPreparation{}, false, nil
	}
	if err != nil {
		return evidence.DependencyPreparation{}, false, fmt.Errorf("read the preparation of key %.12s: %w", key, err)
	}
	rec, err := preparedFrom(payload, key, prefix)
	return rec, err == nil, err
}

// preparedFrom decodes a payload and checks that it is the entry of key and of a generation named by prefix.
func preparedFrom(payload, key, prefix string) (evidence.DependencyPreparation, error) {
	rec, err := evidence.DecodeDependencyPreparation([]byte(payload))
	if err != nil {
		return evidence.DependencyPreparation{}, fmt.Errorf("the recorded preparation of key %.12s: %w", key, err)
	}
	if rec.Key != key || !isGeneration(rec.Volume, prefix) {
		return evidence.DependencyPreparation{}, fmt.Errorf("the recorded preparation of key %.12s names another key or volume", key)
	}
	return rec, nil
}

// isGeneration is the generation shape: the prefix and then exactly 32 lowercase hexadecimal digits.
func isGeneration(volume, prefix string) bool {
	tail, ok := strings.CutPrefix(volume, prefix)
	if !ok || len(tail) != 32 {
		return false
	}
	for _, c := range tail {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
