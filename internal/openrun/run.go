package openrun

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

type run struct {
	cmd    *exec.Cmd
	marker string // in the environment of everything the run starts
	log    *capped
	start  time.Time
	shown  int64         // bytes of the output already answered
	done   chan struct{} // closed once code and took are set
	code   int
	took   time.Duration
}

// run starts a command, or waits on or ends the run of a number.
func (t *Tools) run(a arguments) (string, error) {
	n := a.Number
	if a.Command != "" {
		if err := t.start(a.Command, a.AsRoot); err != nil {
			return "", err
		}
		n = len(t.runs)
	}
	if n < 1 || n > len(t.runs) {
		return "", fmt.Errorf("give a command, or the number of a run (there are %d)", len(t.runs))
	}
	r := t.runs[n-1]
	if a.Stop && a.Command == "" {
		r.end()
	}
	select {
	case <-r.done:
		return fmt.Sprintf("run %d: exit code %d after %.1f s; output in %s\n%s", n, r.code, r.took.Seconds(), r.log.path, r.output()), nil
	case <-time.After(t.wait):
		return fmt.Sprintf("run %d: still running after %.0f s; call run with number %d to wait, add stop to end it; output in %s\n%s",
			n, time.Since(r.start).Seconds(), n, r.log.path, r.output()), nil
	}
}

func (t *Tools) start(command string, asRoot bool) error {
	n := len(t.runs) + 1
	path := filepath.Join(t.logs, fmt.Sprintf("run-%d.log", n))
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_RDWR|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	// A pipe, so the log can be bounded while the command goes on.
	from, to, err := os.Pipe()
	if err != nil {
		f.Close()
		return err
	}
	defer to.Close()
	cmd := exec.Command("sh", "-c", command)
	cmd.Dir, cmd.Stdout, cmd.Stderr = t.dir, to, to
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	marker := fmt.Sprintf("UW_RUN=%d.%d", os.Getpid(), n)
	// git refuses another user's repository: root in the folder of dev, or the reverse.
	cmd.Env = append(os.Environ(), marker, "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=safe.directory", "GIT_CONFIG_VALUE_0=*")
	if t.user != nil && !asRoot {
		if err := t.drop(cmd, to); err != nil {
			f.Close()
			from.Close()
			return fmt.Errorf("the command could not be given to the user %s: %w", t.user.Username, err)
		}
	}
	r := &run{cmd: cmd, marker: marker, log: &capped{path: path, f: f, keep: t.keep}, start: time.Now(), done: make(chan struct{})}
	if err := cmd.Start(); err != nil {
		f.Close()
		from.Close()
		return fmt.Errorf("the command could not be started: %w", err)
	}
	copied := make(chan struct{})
	go func() { // until the last process that holds the pipe is gone
		_, _ = io.Copy(r.log, from)
		from.Close()
		close(copied)
	}()
	go func() {
		_ = cmd.Wait()
		r.code, r.took = cmd.ProcessState.ExitCode(), time.Since(r.start)
		if s, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && s.Signaled() {
			r.code = 128 + int(s.Signal())
		}
		select { // what the command wrote is read; one left in the background never holds the call
		case <-copied:
		case <-time.After(200 * time.Millisecond):
		}
		close(r.done)
	}()
	t.runs = append(t.runs, r)
	return nil
}
