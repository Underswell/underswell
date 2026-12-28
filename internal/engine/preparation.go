package engine

import (
	"strings"
	"time"

	"underswell/internal/sandbox"
	"underswell/internal/sourcedriver"
)

// Preparation is the measured source preparation of an S2 attempt: the elapsed time the engine
// measured, the driver's report of pack, inventory, work-volume and diagnostic bytes per stream per
// child, and the limits whose measurement passed half of them, which go back to the owner.
type Preparation struct {
	Elapsed     time.Duration
	Report      sourcedriver.Report
	OwnerLimits []string
}

// recordPreparation keeps an S2 sandbox's measured preparation with the attempt and logs it, once
// the source container has prepared the worktree and before any agent starts.
func (e *Engine) recordPreparation(a *attempt) {
	if a.sb == nil || a.sb.SourceContainer == "" {
		return
	}
	p := &Preparation{Elapsed: a.sb.SourceElapsed, Report: a.sb.SourceReport,
		OwnerLimits: sandbox.PreparationOwnerLimits(a.sb.SourceElapsed, a.sb.SourceReport)}
	a.preparation = p
	e.logf("source preparation (actor: engine): attempt %s elapsed_ms=%d pack_bytes=%d work_bytes=%d owner_limits=%s",
		a.id, p.Elapsed.Milliseconds(), p.Report.PackBytes, p.Report.WorkBytes, strings.Join(p.OwnerLimits, ";"))
}
