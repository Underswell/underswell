package engine

import (
	"context"
	"errors"

	"underswell/internal/storage"
)

// The typed answers and the ports of Bosun's landing.

// ErrMoved: Bosun's landing found that the target is not what it was. Bosun did not change the
// branch and settled no result, and the candidate stays (the writer may have imported objects).
var ErrMoved = errors.New("the branch was not changed and no result was settled")

// HeldError: Bosun's landing was held before the write. Nothing is written or settled, and the
// candidate stays.
type HeldError struct{ Why error }

func (h *HeldError) Error() string { return "the landing is held: " + h.Why.Error() }

func (h *HeldError) Unwrap() error { return h.Why }

// LandBinding is what Bosun's ports are asked about, all from the settled decision.
type LandBinding struct {
	DecisionID, AttemptID, FinalCommit           string
	EvidenceDigest, SnapshotDigest, ReviewDigest string
	Repository, Ref, ExpectedOld                 string // the target
}

// BosunPorts are the caller's. Look says whether Bosun may still land this decision; an error is
// "no". Begin stores the mark "the write begins": it fails when a stop came first, and a repeat is
// no error.
type BosunPorts struct {
	Look, Begin func(context.Context, LandBinding) error
}

// LandForBosun is Bosun's form of Land: a stored result is returned and a target already at the
// approved commit settles as for a person, before anything is asked. A moved target is ErrMoved,
// and a held landing a *HeldError: neither settles a result. The ports are needed only where they
// would be asked: with the target at the base.
func (e *Engine) LandForBosun(ctx context.Context, decisionID, accountID string, ports BosunPorts) (storage.LandingResult, error) {
	return e.land(ctx, decisionID, accountID, &ports, nil)
}
