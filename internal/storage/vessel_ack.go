package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"underswell/internal/vessel/vesselstate"
	"underswell/internal/vessel/wire"
)

// storedAck reads the execution's stored result inside the delivery's transaction: the same runner
// digest is its ack (found), any other stored result is vesselstate.ErrConflict naming its outcome, none is not found.
func storedAck(ctx context.Context, tx pgx.Tx, executionID, digest string) (wire.Ack, bool, error) {
	var source, outcome, stored string
	var ack wire.Ack
	err := tx.QueryRow(ctx, "SELECT source, outcome, result_digest, ack_id::text, stored_at FROM vessel_results WHERE execution_id = $1", executionID).
		Scan(&source, &outcome, &stored, &ack.AckID, &ack.StoredAt)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return wire.Ack{}, false, nil
	case err != nil:
		return wire.Ack{}, false, fmt.Errorf("vessel deliver: %w", err)
	case source != wire.SourceRunner || stored != digest:
		return wire.Ack{}, true, fmt.Errorf("%w: %s", vesselstate.ErrConflict, outcome)
	}
	ack.ResultDigest = stored
	return ack, true, nil
}

// checkDelivery decodes the stored spec with its claim id and the sealed result, and checks the
// result and the artifacts against them; every refusal is vesselstate.ErrInvalid.
func checkDelivery(spec []byte, claim *string, d wire.Delivery) (wire.Execution, wire.Result, error) {
	var x wire.Execution
	var r wire.Result
	if err := wire.Decode(spec, &x); err != nil || claim == nil {
		return x, r, fmt.Errorf("%w: the stored spec or claim: %v", vesselstate.ErrInvalid, err)
	}
	x.ClaimID = *claim
	if err := wire.Decode(d.Result, &r); err != nil {
		return x, r, fmt.Errorf("%w: %v", vesselstate.ErrInvalid, err)
	}
	if err := errors.Join(r.Check(x), d.Match(r, x.Limits.ArtifactBytes)); err != nil {
		return x, r, fmt.Errorf("%w: %v", vesselstate.ErrInvalid, err)
	}
	return x, r, nil
}
