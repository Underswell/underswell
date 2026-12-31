package api

import (
	"context"
	"sync"
	"time"

	"underswell/internal/storage"
)

// The ports of the sandbox settings' routes.

type sandboxReads interface {
	CurrentSandboxSettings(ctx context.Context) (storage.StoredSandboxSettings, error)
}

type sandboxWrites interface {
	Store(ctx context.Context, r storage.SandboxRevision) error
}

// SandboxSink takes the value in force after a stored revision: the server keeps it in memory for the engine.
type SandboxSink interface{ Replace(bytes int64) }

// SandboxDisk is the engine's last measure of the disk of Docker's volumes.
type SandboxDisk struct {
	AvailBytes, SizeBytes, AvailInodes int64
	MeasuredAt                         time.Time
	Source                             string
}

// SandboxMeasure is what the engine has measured. The zero value is nothing measured: GET answers "disk": null and POST applies no room rule.
type SandboxMeasure struct {
	Disk                   *SandboxDisk
	Slots                  int
	RoomAttempts           *int
	LargestRecentPeakBytes *int64
}

// SandboxFacts is the engine's port to the measure; a nil port is nothing measured.
type SandboxFacts interface{ SandboxMeasure() SandboxMeasure }

type sandboxHandler struct {
	*handler
	// changing is held from a change's read to its publication, so that each act names its own revision and value.
	changing sync.Mutex
	reads    sandboxReads
	writes   sandboxWrites
	sink     SandboxSink
	facts    SandboxFacts
}

func (h *sandboxHandler) measure() SandboxMeasure {
	if h.facts == nil {
		return SandboxMeasure{}
	}
	return h.facts.SandboxMeasure()
}
