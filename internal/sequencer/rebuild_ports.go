package sequencer

import (
	"context"

	"underswell/internal/engine"
	"underswell/internal/storage"
)

// A plan entry's try follows its task to the newest rebuild, and after another lane landed the sequencer asks the
// engine to rebuild a stale passing candidate at the new head. Two ports of their own, asserted at New on Config.Reads
// and Config.Engine: with either absent no try follows a rebuild and none is asked (lanes A).

// RebuildReads are the settled reads of the rebuilds. *storage.SettledReader is the real one.
type RebuildReads interface {
	RebuildsFrom(ctx context.Context, sourceTaskID string) ([]storage.Rebuild, error)
	TaskBase(ctx context.Context, taskID string) (string, error)
	SwitchFlips(ctx context.Context, project string, limit int) ([]storage.StoredSwitchFlip, error)
}

// Rebuilder is the engine's rebuild. *engine.Engine is the real one.
type Rebuilder interface {
	Rebuild(ctx, run context.Context, r engine.RebuildRequest) (engine.Submitted, error)
}

var (
	_ RebuildReads = (*storage.SettledReader)(nil)
	_ Rebuilder    = (*engine.Engine)(nil)
)

// rebuildPorts are both ports, or nil.
type rebuildPorts struct {
	reads  RebuildReads
	engine Rebuilder
}

// rebuildPortsOf asserts the two ports on the configuration's reads and engine.
func rebuildPortsOf(c Config) *rebuildPorts {
	reads, ok := c.Reads.(RebuildReads)
	eng, ok2 := c.Engine.(Rebuilder)
	if !ok || !ok2 {
		return nil
	}
	return &rebuildPorts{reads, eng}
}
