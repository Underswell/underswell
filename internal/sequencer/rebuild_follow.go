package sequencer

import (
	"context"
	"fmt"
	"strings"

	"underswell/internal/engine"
	"underswell/internal/storage"
)

// maxFollow bounds a try's chain of rebuilds: one per landing in another lane while the try waits for its own.
const maxFollow = 64

// follow is the try as its newest rebuild: the newest rebuild of the try's task, then the newest rebuild of that
// one, in turn; its state is the entry try's, and "landed" on it is the entry's landing. With no rebuild ports, the
// try itself.
func (s *Sequencer) follow(ctx context.Context, tr Try) (Try, error) {
	if s.rb == nil {
		return tr, nil
	}
	for range maxFollow {
		rebuilds, err := s.rb.reads.RebuildsFrom(ctx, tr.TaskID)
		if err != nil || len(rebuilds) == 0 {
			return tr, err
		}
		tr.rebuild = rebuilds[len(rebuilds)-1]
		tr.TaskID = tr.rebuild.TaskID
	}
	return tr, fmt.Errorf("sequencer: task %s has a chain of more than %d rebuilds", tr.TaskID, maxFollow)
}

// conflictOf is the conflicted paths of a followed rebuild whose replay conflicted: its attempt failed with the
// engine's reason (engine.RebuildConflict); "" for any other end and for a try that follows no rebuild.
func conflictOf(tr Try, a storage.SettledAttempt) string {
	paths, ok := strings.CutPrefix(a.Reason, engine.RebuildConflict)
	if tr.rebuild.TaskID == "" || a.Status != "failed" || !ok {
		return ""
	}
	if paths == "" {
		return "(no path named)"
	}
	return paths
}
