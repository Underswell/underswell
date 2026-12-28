package sandbox

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"underswell/internal/sourcedriver"
)

// ErrTargetReadTimeout is a read that passed TargetReadTimeout.
var ErrTargetReadTimeout = errors.New("the target read passed its limit")

// TargetReadRequest is what the engine asks one read for.
type TargetReadRequest struct {
	Instance      string // the engine's --instance
	ProjectVolume string
	TargetRef     string
	Base          string
}

// TargetReadResult is a read's fixed result: the target's commit, or one code of
// sourcedriver.ReadCodes; and the measured time.
type TargetReadResult struct {
	Commit  string
	Code    string
	Elapsed time.Duration
	// Path is the refused path of a "metadata" result, taken only from the reader's one exact stderr
	// line and validated again here, or "".
	Path string
}

// ReadTarget runs one single-use target-read container and removes it by its exact name through the
// cleanup tool, whatever the outcome. Only a fixed result is accepted; anything else, a truncated
// stream or the limit is an error that never quotes the reader's output. The project volume is
// mounted read-only and never removed.
func (e *Engine) ReadTarget(ctx context.Context, req TargetReadRequest) (TargetReadResult, error) {
	newID := e.newReadID
	if newID == nil {
		newID = randomUUID
	}
	id, err := newID()
	if err != nil {
		return TargetReadResult{}, fmt.Errorf("target read: %w", err)
	}
	spec := TargetReadSpec{ReadID: id, Instance: req.Instance, Image: e.Image, ProjectVolume: req.ProjectVolume, TargetRef: req.TargetRef, Base: req.Base}
	args, err := TargetReadArgs(spec, e.Checker)
	if err != nil {
		return TargetReadResult{}, fmt.Errorf("target read: %w", err)
	}
	limit := e.readTimeout
	if limit == 0 {
		limit = TargetReadTimeout
	}
	began := time.Now()
	limited, cancel := context.WithDeadline(ctx, began.Add(limit)) // one start: a read that times out measures at least its limit
	defer cancel()
	if err := e.requireFreeNames(limited, []struct{ kind, name string }{{"container", spec.ContainerName()}}); err != nil {
		if errors.Is(limited.Err(), context.DeadlineExceeded) {
			err = errors.Join(ErrTargetReadTimeout, err)
		}
		return TargetReadResult{Elapsed: time.Since(began)}, fmt.Errorf("target read: %w", err)
	}
	out, runErr := e.Docker.RunCapped(limited, nil, sourcedriver.DiagnosticCap, args...)
	elapsed := time.Since(began)
	timedOut := errors.Is(limited.Err(), context.DeadlineExceeded)
	cancel()
	rmErr := e.removeRead(ctx, id)
	res, err := readResult(out, runErr, timedOut, limit)
	if err != nil || rmErr != nil {
		return TargetReadResult{Elapsed: elapsed}, errors.Join(err, rmErr)
	}
	res.Elapsed = elapsed
	return res, nil
}

// readResult accepts exactly one of the reader's fixed results.
func readResult(out Capped, runErr error, timedOut bool, limit time.Duration) (TargetReadResult, error) {
	switch {
	case timedOut:
		return TargetReadResult{}, fmt.Errorf("%w of %ds", ErrTargetReadTimeout, int(limit/time.Second))
	case runErr != nil:
		return TargetReadResult{}, fmt.Errorf("target read: the container did not run: %w", runErr)
	case out.StdoutTotal > sourcedriver.DiagnosticCap || out.StderrTotal > sourcedriver.DiagnosticCap:
		return TargetReadResult{}, fmt.Errorf("target read: output truncated past %d bytes", sourcedriver.DiagnosticCap)
	}
	line, ok := strings.CutSuffix(string(out.Stdout), "\n")
	if ok && !strings.Contains(line, "\n") {
		switch {
		case out.ExitCode == 0 && commitPattern.MatchString(line):
			return TargetReadResult{Commit: line}, nil
		case out.ExitCode == 2 && line == sourcedriver.CodeArguments,
			out.ExitCode == 1 && line != sourcedriver.CodeArguments && slices.Contains(sourcedriver.ReadCodes, line):
			return TargetReadResult{Code: line, Path: refusedPath(line, out.Stderr)}, nil
		}
	}
	return TargetReadResult{}, fmt.Errorf("target read: exit %d with a result that is not one of the fixed results (%d bytes)", out.ExitCode, out.StdoutTotal)
}

// metadataPathLine is the start of the reader's one stderr line that names a refused path.
const metadataPathLine = "uw-target-read: validate source metadata: metadata: unexpected metadata "

// refusedPath is the path of a "metadata" result whose whole stderr is exactly the reader's one
// line, LF-ended, with a path that passes sourcedriver.ValidRefusedPath; otherwise "".
func refusedPath(code string, stderr []byte) string {
	if code != sourcedriver.CodeMetadata {
		return ""
	}
	rest, ok := strings.CutPrefix(string(stderr), metadataPathLine)
	path, ended := strings.CutSuffix(rest, "\n")
	if !ok || !ended || !sourcedriver.ValidRefusedPath(path) {
		return ""
	}
	return path
}

// removeRead removes one read container by its exact name, actor-logged, outside a context
// that may have ended.
func (e *Engine) removeRead(ctx context.Context, id string) error {
	name := "uw-read-" + id
	if !IsTargetReadContainer(name) {
		return fmt.Errorf("%q is not a target-read container name", name)
	}
	stop, done := detached(ctx)
	defer done()
	args := []string{"rm", "--force", name}
	fmt.Fprintf(e.Log, "cleanup (actor: %s, target read %s): docker %s\n", e.Actor, id, strings.Join(args, " "))
	_, err := e.Docker.Run(stop, nil, args...)
	return err
}

// RecoverTargetReads is the start-up recovery: every container labelled uw.role=target-read whose
// uw.instance is this engine's and whose name is exactly a read container's is removed through the
// cleanup tool; every other one is reported, never removed. It returns the reported ones.
func (e *Engine) RecoverTargetReads(ctx context.Context, instance string) ([]string, error) {
	if !ValidInstance(instance) {
		return nil, fmt.Errorf("engine instance %q cannot scope a recovery", instance)
	}
	res, err := e.docker(ctx, nil, "ps", "--all", "--format", `{{.Names}} {{.Label "`+LabelInstance+`"}}`,
		"--filter=label=uw.role="+RoleTargetRead)
	if err != nil {
		return nil, fmt.Errorf("listing the target-read containers: %w", err)
	}
	var reported []string
	var failed []error
	for _, line := range strings.Split(strings.TrimSpace(res.Stdout), "\n") {
		if line == "" {
			continue
		}
		name, owner, _ := strings.Cut(line, " ")
		id := strings.TrimPrefix(name, "uw-read-")
		if owner != instance || !IsTargetReadContainer(name) {
			reported = append(reported, line)
			fmt.Fprintf(e.Log, "recover (actor: %s): target-read container %q of instance %q is not this engine's; not removed\n", e.Actor, name, owner)
			continue
		}
		if err := e.removeRead(ctx, id); err != nil {
			failed = append(failed, fmt.Errorf("remove %s: %w", name, err))
		}
	}
	return reported, errors.Join(failed...)
}

// randomUUID is a random (version 4) lower-case UUID.
func randomUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
