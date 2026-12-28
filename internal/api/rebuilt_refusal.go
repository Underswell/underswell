package api

import (
	"context"
	"errors"
	"fmt"

	"underswell/internal/storage"
)

// notRebuilt refuses a decision on a rebuilt task with a *DecisionRebuilt, before any write; a task that already
// has its decision keeps the 409 of Q1, a *DecisionConflict with the original.
func (h *handler) notRebuilt(ctx context.Context, id string) error {
	as, err := h.rebuiltAs(ctx, id)
	if err != nil || as == "" {
		return err
	}
	original, err := h.settled.TaskDecision(ctx, id)
	switch {
	case err == nil:
		return &DecisionConflict{Original: original}
	case !errors.Is(err, storage.ErrNoDecision):
		return fmt.Errorf("read the decision of a rebuilt task: %w", err)
	}
	return &DecisionRebuilt{TaskID: id, RebuiltAs: as}
}
