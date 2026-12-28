package sandbox

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"underswell/internal/sourcedriver"
)

var (
	// ErrExportTargetMoved is the exporter's target-moved: the ref is not at the landed commit.
	ErrExportTargetMoved = errors.New("the target is not at the landed commit")
	// ErrExportHeaderMismatch is the exporter's header-mismatch: no byte was forwarded.
	ErrExportHeaderMismatch = errors.New("the bundle is not the landed binding")
	// ErrExportTimeout is an export that passed ExportTimeout.
	ErrExportTimeout = errors.New("the export passed its limit")
)

const (
	// ExportTimeout bounds the whole export: its own limit with its own value, not an alias of
	// LandTimeout.
	ExportTimeout = 60 * time.Second

	// ExportOwnerMark is half of the limit: an export measured past it is reported to the owner with
	// its time and bundle size. No agent raises the limit.
	ExportOwnerMark = ExportTimeout / 2
)

// exportedShallow is what may follow the success line's binding: full commit ids, at most
// sourcedriver.ExportShallowMax of them.
var exportedShallow = regexp.MustCompile(`^ shallow( [0-9a-f]{40})+$`)

// ExportNeedsOwner says whether a measured export time goes back to the owner.
func ExportNeedsOwner(elapsed time.Duration) bool { return elapsed > ExportOwnerMark }

// Exported is what one export measured: its whole time and the bundle bytes streamed.
type Exported struct {
	Elapsed time.Duration
	Bytes   int64
	Shallow []string // the commits the bundle stands on without their parents
}

// ExportRequest is what the engine asks one export for, all from the settled landing.
type ExportRequest struct {
	Instance      string // the engine's --instance
	ProjectVolume string
	TargetRef     string // refs/heads/<branch>
	Commit        string // the settled landed commit
}

// Export runs one one-shot export container and removes it by its exact name through the cleanup
// tool, whatever the outcome. The bundle goes to the writer start returns, called once, with the
// checked ref and commit, when the exporter's first byte arrives; before that, a refusal never
// starts the stream. Only the exporter's exact success line naming the requested binding is
// success; anything else, a stderr past the diagnostic cap or the limit is an error that never
// quotes the exporter's output. The project volume is mounted read-only and never removed; no host
// file is written.
func (e *Engine) Export(ctx context.Context, req ExportRequest, start func(ref, commit string) io.Writer) (Exported, error) {
	newID := e.newReadID
	if newID == nil {
		newID = randomUUID
	}
	id, err := newID()
	if err != nil {
		return Exported{}, fmt.Errorf("export: %w", err)
	}
	spec := ExportSpec{ExportID: id, Instance: req.Instance, Image: e.Image, ProjectVolume: req.ProjectVolume, TargetRef: req.TargetRef, Commit: req.Commit}
	args, err := ExportArgs(spec, e.Checker)
	if err != nil {
		return Exported{}, fmt.Errorf("export: %w", err)
	}
	limit := e.exportTimeout
	if limit == 0 {
		limit = ExportTimeout
	}
	limited, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	clock := e.exportClock
	if clock == nil {
		clock = stopwatch
	}
	elapsed := clock()
	if err := e.requireFreeNames(limited, []struct{ kind, name string }{{"container", spec.ContainerName()}}); err != nil {
		if errors.Is(limited.Err(), context.DeadlineExceeded) {
			err = errors.Join(ErrExportTimeout, err)
		}
		return Exported{Elapsed: elapsed()}, fmt.Errorf("export: %w", err)
	}
	out := &lazyStart{start: func() io.Writer { return start(req.TargetRef, req.Commit) }}
	res, runErr := e.Docker.RunStreamed(limited, out, sourcedriver.DiagnosticCap, args...)
	got := Exported{Elapsed: elapsed(), Bytes: res.StdoutTotal}
	timedOut := errors.Is(limited.Err(), context.DeadlineExceeded)
	cancel()
	if ExportNeedsOwner(got.Elapsed) {
		fmt.Fprintf(e.Log, "owner mark: export %s took %s for %d bundle bytes, past %s of its %s limit\n", id, got.Elapsed.Round(time.Millisecond), got.Bytes, ExportOwnerMark, limit)
	}
	rmErr := e.removeExport(ctx, id)
	shallow, resErr := exportResult(res, runErr, timedOut, limit, out.w != nil, req)
	got.Shallow = shallow
	return got, errors.Join(resErr, rmErr)
}

// stopwatch starts the wall clock and returns how long it has run.
func stopwatch() func() time.Duration {
	began := time.Now()
	return func() time.Duration { return time.Since(began) }
}

// lazyStart calls start on the first byte and forwards every byte to what it returned.
type lazyStart struct {
	start func() io.Writer
	w     io.Writer
}

func (l *lazyStart) Write(p []byte) (int, error) {
	if l.w == nil {
		l.w = l.start()
	}
	return l.w.Write(p)
}

// exportResult accepts exactly the exporter's success line for the requested binding after a
// streamed bundle, and returns the shallow commits that line names; it names target-moved and
// header-mismatch, which come before any byte.
func exportResult(res Capped, runErr error, timedOut bool, limit time.Duration, started bool, req ExportRequest) ([]string, error) {
	switch {
	case timedOut:
		return nil, fmt.Errorf("%w of %ds", ErrExportTimeout, int(limit/time.Second))
	case runErr != nil:
		return nil, fmt.Errorf("export: the container did not run to its end: %w", runErr)
	case res.StderrTotal > sourcedriver.DiagnosticCap:
		return nil, fmt.Errorf("export: its result line was truncated past %d bytes", sourcedriver.DiagnosticCap)
	}
	line, ok := strings.CutSuffix(string(res.Stderr), "\n")
	if !ok || strings.Contains(line, "\n") {
		return nil, fmt.Errorf("export: exit %d without one result line (%d bytes)", res.ExitCode, res.StderrTotal)
	}
	code, _, _ := strings.Cut(line, " ")
	rest, bound := strings.CutPrefix(line, "exported "+req.Commit+" "+req.TargetRef)
	switch {
	case res.ExitCode == 0 && started && bound && rest == "":
		return nil, nil
	case res.ExitCode == 0 && started && bound && exportedShallow.MatchString(rest) && len(strings.Fields(rest)) <= 1+sourcedriver.ExportShallowMax:
		return strings.Fields(rest)[1:], nil
	case res.ExitCode == 1 && !started && code == sourcedriver.ExportCodeTargetMoved:
		return nil, fmt.Errorf("export: %w", ErrExportTargetMoved)
	case res.ExitCode == 1 && !started && line == sourcedriver.ExportCodeHeaderMismatch:
		return nil, fmt.Errorf("export: %w", ErrExportHeaderMismatch)
	}
	return nil, fmt.Errorf("export: exit %d with a result that is not the requested bundle (%d bundle bytes)", res.ExitCode, res.StdoutTotal)
}

// removeExport removes one export container by its exact name, actor-logged, outside a context
// that may have ended.
func (e *Engine) removeExport(ctx context.Context, id string) error {
	name := "uw-export-" + id
	if !IsExportContainer(name) {
		return fmt.Errorf("%q is not an export container name", name)
	}
	stop, done := detached(ctx)
	defer done()
	args := []string{"rm", "--force", name}
	fmt.Fprintf(e.Log, "cleanup (actor: %s, export %s): docker %s\n", e.Actor, id, strings.Join(args, " "))
	_, err := e.Docker.Run(stop, nil, args...)
	return err
}
