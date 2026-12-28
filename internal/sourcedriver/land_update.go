package sourcedriver

import (
	"bufio"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

// The conditional branch update as one prepared transaction, which replaces the row "Conditional
// branch update" of the table. Child A, "update-ref --stdin", holds Git's own lock on REF from
// prepare to commit; child B, "symbolic-ref -q REF", reads the target while the lock is held. One
// transaction, one update line: never a second update.

const (
	// LandLimit is the writer's own limit, inside the engine's 60 s.
	LandLimit = 50 * time.Second
	// LockedReadLimit bounds child B, so the prepared window is bounded (at most 5 s); past it the
	// writer aborts.
	LockedReadLimit = 5 * time.Second
	// stopGrace is how long the writer waits for child A after closing its stdin before SIGTERM.
	stopGrace = 2 * time.Second
)

const updateStep = "conditional branch update"

// lockedReadLimit and stopAfter are LockedReadLimit and stopGrace, as variables so that the
// package's own checks can shorten them.
var lockedReadLimit, stopAfter = LockedReadLimit, stopGrace

// transaction is child A: its stdin, its stdout as lines, its bounded stderr and its exit.
// stdoutOver is set before the exit is sent: stdout passed DiagnosticCap in all, or could not be
// read to its end as lines.
type transaction struct {
	cmd        *exec.Cmd
	stdin      io.WriteCloser
	lines      chan string
	stderr     *bounded
	exited     chan error
	stdoutOver bool
	ended      bool
	err        error
}

// startTransaction starts child A without a context: the writer's limit never kills it (close
// stdin, then SIGTERM, never SIGKILL).
func (d *driver) startTransaction(argv []string) (*transaction, error) {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env, cmd.Dir = d.env, d.ps.Tmp
	tx := &transaction{cmd: cmd, lines: make(chan string), stderr: &bounded{cap: DiagnosticCap}, exited: make(chan error, 1)}
	cmd.Stderr = tx.stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	tx.stdin = stdin
	go func() {
		counted := &bounded{cap: DiagnosticCap}
		s := bufio.NewScanner(io.TeeReader(stdout, counted))
		s.Buffer(make([]byte, 0, 256), DiagnosticCap)
		for s.Scan() {
			tx.lines <- s.Text()
		}
		close(tx.lines)
		_, rest := io.Copy(counted, stdout) // a line past the cap: read the rest before Wait
		tx.stdoutOver = s.Err() != nil || rest != nil || counted.truncated()
		tx.exited <- cmd.Wait()
	}()
	return tx, nil
}

// send writes each line, ended by LF.
func (tx *transaction) send(lines ...string) bool {
	for _, l := range lines {
		if _, err := io.WriteString(tx.stdin, l+"\n"); err != nil {
			return false
		}
	}
	return true
}

// expect reads child A's next line and requires it to be want, before the writer's limit.
func (tx *transaction) expect(ctx context.Context, want string) bool {
	select {
	case l, ok := <-tx.lines:
		return ok && l == want
	case <-ctx.Done():
		return false
	}
}

// end closes child A's stdin (Git then aborts an open transaction), waits stopGrace for its exit,
// then sends SIGTERM and waits; it never sends SIGKILL. It returns child A's exit error.
func (tx *transaction) end() error {
	if tx.ended {
		return tx.err
	}
	tx.ended = true
	_ = tx.stdin.Close()
	go func() {
		for range tx.lines { // lines nobody reads any more must not block child A's Wait
		}
	}()
	select {
	case tx.err = <-tx.exited:
	case <-time.After(stopAfter):
		_ = tx.cmd.Process.Signal(syscall.SIGTERM)
		tx.err = <-tx.exited
	}
	return tx.err
}

// abort sends abort and ends child A; nothing was committed.
func (tx *transaction) abort() {
	tx.send("abort")
	_ = tx.end()
}

// landUpdate is the mechanism with its closed outcome table.
func (d *driver) landUpdate(dst func(...string) []string, destination string, a LandArgs) LandResult {
	tx, err := d.startTransaction(dst("update-ref", "--stdin"))
	if err != nil {
		return landFailure(updateStep, LandCodeFailed)
	}
	if !tx.send("start") || !tx.expect(d.ctx, "start: ok") {
		_ = tx.end()
		return landFailure(updateStep, LandCodeFailed)
	}
	if !tx.send("option no-deref", "update "+a.TargetRef+" "+a.New+" "+a.Old, "prepare") || !tx.expect(d.ctx, "prepare: ok") {
		_ = tx.end()
		return d.notPrepared(dst, destination, a)
	}
	exit, r := d.lockedRead(dst, a)
	switch {
	case r.Code != "":
		tx.abort()
		return r
	case exit == 0:
		tx.abort()
		return landFailure(updateStep, LandCodeSymbolicTarget)
	case exit != 1:
		tx.abort()
		return landFailure(updateStep, LandCodeTargetUnreadable)
	}
	committed := tx.send("commit") && tx.expect(d.ctx, "commit: ok")
	if exitErr := tx.end(); committed && exitErr == nil && !tx.stderr.truncated() && !tx.stdoutOver {
		return LandResult{Code: LandUpdated}
	}
	return landFailure(updateStep, LandCodeUpdateUncertain)
}

// lockedRead is child B, the row "Reject symbolic target" run under the lock, with its own limit.
func (d *driver) lockedRead(dst func(...string) []string, a LandArgs) (int, LandResult) {
	ctx, cancel := context.WithTimeout(d.ctx, lockedReadLimit)
	defer cancel()
	b := &driver{ctx: ctx, ps: d.ps, env: d.env}
	return b.landStep("reject symbolic target under the lock", dst("symbolic-ref", "-q", a.TargetRef))
}

// notPrepared reads the target after a prepare that did not answer "prepare: ok". A left REF.lock
// is reported with its path and never touched; another commit than OLD is the known CAS failure;
// anything else is not known.
func (d *driver) notPrepared(dst func(...string) []string, destination string, a LandArgs) LandResult {
	lock := filepath.Join(destination, filepath.FromSlash(a.TargetRef)+".lock")
	if _, err := os.Lstat(lock); err == nil {
		return LandResult{Code: LandCodeUpdateUncertain, Step: updateStep, Lock: lock}
	}
	commit, r := d.landCommit("trusted target read", dst("show-ref", "--verify", "--hash", a.TargetRef))
	if r.Code != "" || commit == "" || commit == a.Old {
		return landFailure(updateStep, LandCodeUpdateUncertain)
	}
	return LandResult{Code: LandCodeUpdateRefused, Observed: commit, Step: updateStep}
}
