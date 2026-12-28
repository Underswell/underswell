package engine

// P1, the failed-attempt observation (addendum B): after logDiff's gate, the hook reads once the
// stdout of the attempt's own identity container (docker logs, no --follow), decodes it in memory
// with internal/termobs and writes one bounded observation to the engine's process log only.
// Nothing reaches the ledger, the evidence, the digest, a gate or a verdict, and no outcome
// changes: a read that fails is one "not read: <code>" line.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"

	"underswell/internal/streamwatch"
	"underswell/internal/termobs"
)

// logsOnce reads a container's stdout once, without following it.
type logsOnce interface {
	Once(ctx context.Context, container string) (io.ReadCloser, error)
}

// identityLogs is the one reader of an exited identity's stdout; the e2e-tag fakes replace it.
var identityLogs logsOnce = dockerLogsOnce{}

const (
	terminalTimeout = 20 * time.Second     // The value of diffTimeout and probeTimeout
	terminalCap     = streamwatch.MaxEvent // 16 MiB, not raised
)

// terminalReadLimit is terminalTimeout; the e2e-tag fakes shorten it to reach the deadline quickly.
var terminalReadLimit = terminalTimeout

// dockerLogsOnce runs `docker logs <container>` with no --follow. Its stderr is not read (the
// command's own stderr goes nowhere); Close stops the command if it still runs and reports how it
// ended. sandbox.Docker.RunCapped cannot be used: it drains everything past its cap, so this is the
// smallest reader that stops at the cap.
type dockerLogsOnce struct{}

type onceStream struct {
	cmd    *exec.Cmd
	stdout io.ReadCloser
	eof    bool
}

func (dockerLogsOnce) Once(ctx context.Context, container string) (io.ReadCloser, error) {
	cmd := exec.CommandContext(ctx, "docker", "logs", container)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.WaitDelay = time.Second
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &onceStream{cmd: cmd, stdout: stdout}, nil
}

func (s *onceStream) Read(p []byte) (int, error) {
	n, err := s.stdout.Read(p)
	if errors.Is(err, io.EOF) {
		s.eof = true
	}
	return n, err
}

// Close returns how the command ended after a read to its end; before its end, it kills the
// command, so the rest is never drained, and waits for it.
func (s *onceStream) Close() error {
	if !s.eof {
		_ = s.cmd.Process.Kill()
		_ = s.cmd.Wait()
		return nil
	}
	return s.cmd.Wait()
}

// terminalExtra is one more block of the observation, e2e build only: it reads each line the
// observation reads, then writes its block.
type terminalExtra interface {
	Line(line []byte)
	writeTo(b *strings.Builder)
}

// logTerminal writes, for an attempt that failed or errored (logDiff's gate), the observation of
// its identity's stdout to the process log in one write, between termobs' markers, with the read's
// measured time and bytes, then the build's extra blocks.
func (e *Engine) logTerminal(ctx context.Context, a *attempt) {
	if (a.reason == "" && !a.errored) || e.cfg.Log == nil {
		return
	}
	start := time.Now()
	runtime := e.runtimeOn(a).Runtime.Name()
	dec, err := termobs.NewDecoder(runtime)
	var extras []terminalExtra
	code, n := "unknown runtime", int64(0)
	if err == nil {
		extras = terminalExtras(runtime)
		code, n = e.readIdentity(ctx, a, func(line []byte) {
			dec.Line(line)
			for _, x := range extras {
				x.Line(line)
			}
		})
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s attempt=%s read_ms=%d bytes=%d\n", termobs.BlockStart, a.id, time.Since(start).Milliseconds(), n)
	if code != "" {
		fmt.Fprintf(&b, "not read: %s\n", code)
	}
	if dec != nil {
		b.Write(dec.Observation(a.id, code).Encode())
		b.WriteByte('\n')
	}
	for _, x := range extras {
		x.writeTo(&b)
	}
	fmt.Fprintf(&b, "%s attempt=%s\n", termobs.BlockEnd, a.id)
	_, _ = io.WriteString(e.cfg.Log, b.String())
}

// readIdentity feeds the identity's stdout to feed line by line, once, and returns "" for a
// complete read or a closed code (termobs.Codes), with the bytes read. Errors are never quoted.
func (e *Engine) readIdentity(ctx context.Context, a *attempt, feed func([]byte)) (string, int64) {
	if !a.has("container", IdentityName(a.id)) {
		return "no container", 0
	}
	pctx, cancel := detached(ctx)
	defer cancel()
	rctx, rcancel := context.WithTimeout(pctx, terminalReadLimit)
	defer rcancel()
	rc, err := identityLogs.Once(rctx, IdentityName(a.id))
	if err != nil {
		return readCode(rctx, err), 0
	}
	// The limit keeps bufio from asking the source for one byte past the cap.
	br := bufio.NewReaderSize(io.LimitReader(rc, terminalCap), 64<<10)
	var line []byte
	var n int64
	for {
		chunk, err := br.ReadSlice('\n')
		n += int64(len(chunk))
		line = append(line, chunk...)
		if err == nil {
			feed(line)
			line = line[:0]
		}
		if n >= terminalCap {
			_ = rc.Close() // stops the command at the cap: the rest is not drained
			return "input cap", n
		}
		switch {
		case err == nil, errors.Is(err, bufio.ErrBufferFull):
		case errors.Is(err, io.EOF):
			if len(line) > 0 {
				feed(line)
			}
			cerr := rc.Close()
			switch {
			case rctx.Err() != nil:
				return readCode(rctx, rctx.Err()), n
			case cerr != nil:
				return "docker error", n
			case n == 0:
				return "no log", 0
			}
			return "", n
		default:
			_ = rc.Close()
			return readCode(rctx, err), n
		}
	}
}

// readCode maps a read's failure to its closed code.
func readCode(rctx context.Context, err error) string {
	switch {
	case errors.Is(rctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded):
		return "deadline"
	case errors.Is(err, context.Canceled):
		return "cancelled"
	}
	return "docker error"
}
