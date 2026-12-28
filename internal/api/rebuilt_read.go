package api

import (
	"context"
	"fmt"
)

// rebuiltAs is the newest rebuild task of the source task, "" for a task never rebuilt: the last of its task_rebuilds
// rows (017) by source task ID, oldest first. No migration.
func (h *handler) rebuiltAs(ctx context.Context, id string) (string, error) {
	rebuilds, err := h.settled.RebuildsFrom(ctx, id)
	if err != nil {
		return "", fmt.Errorf("read the task's rebuilds: %w", err)
	}
	if len(rebuilds) == 0 {
		return "", nil
	}
	return rebuilds[len(rebuilds)-1].TaskID, nil
}
