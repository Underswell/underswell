package engine

import (
	"context"
	"errors"
	"fmt"
	"io"

	"underswell/internal/sandbox"
	"underswell/internal/storage"
)

// The owner's export of a landed decision. The engine reads the settled decision and its terminal
// result; only an approved decision whose result is "landed" at the decision's own commit reaches
// the one-shot read-only export container, bound to the decision's project volume and target ref and
// that commit. The in-container exporter checks the branch and the bundle header against that
// binding before any byte, so a concurrent later landing cannot substitute another revision; no new
// lock or export state is added. The export takes neither the engine's slot nor a lock of its own,
// writes nothing, settles nothing and calls no model.

var (
	// ErrNotLanded: the decision has no settled "landed" result at its own commit.
	ErrNotLanded = errors.New("the decision has not landed")
	// ErrExportTargetMoved: the target ref is not at the landed commit (uw-export target-moved).
	ErrExportTargetMoved = errors.New("the target is not at the landed commit")
	// ErrExportHeaderMismatch: the bundle header is not the landed binding (uw-export header-mismatch).
	ErrExportHeaderMismatch = errors.New("the bundle is not the landed binding")
)

// ExportRequest is one export's binding, all from the settled decision and its result.
type ExportRequest struct {
	ProjectVolume string
	TargetRef     string
	Commit        string
}

// Exporter is the read-only export container. It calls start at most once, before the first byte,
// with the checked ref and commit, and streams the bundle to the writer start returns. Before start
// it refuses with ErrExportTargetMoved or ErrExportHeaderMismatch; an error after start is a cut
// stream. On success it returns the commits of the project's shallow file, none for a full history.
type Exporter interface {
	Export(ctx context.Context, req ExportRequest, start func(ref, commit string) io.Writer) (shallow []string, err error)
}

// Export streams the bundle of one landed decision. Before start it refuses with
// storage.ErrNoDecision, ErrNotApproved, ErrLandingNotConfigured, ErrNotLanded or the exporter's
// refusals; a read failure is returned as it is.
func (e *Engine) Export(ctx context.Context, decisionID string, start func(ref, commit string) io.Writer) error {
	if e.cfg.LandingReads == nil || e.cfg.Exporter == nil {
		return fmt.Errorf("engine: %w", ErrLandingNotConfigured)
	}
	if err := e.enter(); err != nil {
		return err
	}
	defer e.leave()
	if err := e.start(ctx); err != nil {
		return err
	}
	req, err := e.landedBinding(ctx, decisionID)
	if err != nil {
		return err
	}
	if _, err := e.cfg.Exporter.Export(ctx, req, start); err != nil {
		return fmt.Errorf("engine: export %s: %w", decisionID, err)
	}
	return nil
}

// landedBinding reads the approved decision and its settled landed result.
func (e *Engine) landedBinding(ctx context.Context, decisionID string) (ExportRequest, error) {
	d, err := e.cfg.LandingReads.Decision(ctx, decisionID)
	if err != nil {
		return ExportRequest{}, fmt.Errorf("engine: export: %w", err)
	}
	if d.Action != "approve" {
		return ExportRequest{}, fmt.Errorf("engine: export %s: %w", decisionID, ErrNotApproved)
	}
	r, err := e.cfg.LandingReads.LandingResult(ctx, d.ID)
	switch {
	case errors.Is(err, storage.ErrNoLandingResult):
		return ExportRequest{}, fmt.Errorf("engine: export %s: %w", decisionID, ErrNotLanded)
	case err != nil:
		return ExportRequest{}, fmt.Errorf("engine: export %s: the terminal result: %w", decisionID, err)
	case r.Outcome != "landed" || r.FinalCommit != d.FinalCommit:
		return ExportRequest{}, fmt.Errorf("engine: export %s: %w (%s)", decisionID, ErrNotLanded, r.Outcome)
	}
	return ExportRequest{ProjectVolume: d.Repository, TargetRef: d.Ref, Commit: r.FinalCommit}, nil
}

type exportRunner interface {
	Export(ctx context.Context, req sandbox.ExportRequest, start func(ref, commit string) io.Writer) (sandbox.Exported, error)
}

var (
	_ exportRunner = (*sandbox.Engine)(nil)
	_ Exporter     = SandboxExporter{}
)

// SandboxExporter runs the export container with the engine's instance and maps its two refusals to
// the engine's.
type SandboxExporter struct {
	Runs     exportRunner
	Instance string // the engine's --instance
}

func (s SandboxExporter) Export(ctx context.Context, req ExportRequest, start func(ref, commit string) io.Writer) ([]string, error) {
	got, err := s.Runs.Export(ctx, sandbox.ExportRequest{Instance: s.Instance, ProjectVolume: req.ProjectVolume,
		TargetRef: req.TargetRef, Commit: req.Commit}, start)
	for _, m := range []struct{ sandbox, engine error }{
		{sandbox.ErrExportTargetMoved, ErrExportTargetMoved},
		{sandbox.ErrExportHeaderMismatch, ErrExportHeaderMismatch},
	} {
		if errors.Is(err, m.sandbox) {
			return nil, fmt.Errorf("%w (%w)", m.engine, err)
		}
	}
	if err != nil {
		return nil, err
	}
	return got.Shallow, nil
}
