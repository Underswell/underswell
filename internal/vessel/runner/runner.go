package runner

import (
	"fmt"
	"io"
	"time"

	"underswell/internal/vessel/record"
	"underswell/internal/vessel/wire"
)

// Info is the runner build: version, Code commit and the binary's sha256, reported in hello.
type Info struct{ Version, Commit, BinarySHA256 string }

// Hooks are the proof build's seams; the release build leaves them nil. Hold stops at a named
// boundary until released; DropAck discards one delivery answer as if the read failed; FlipInput
// changes a received input before its check.
type Hooks struct {
	Hold      func(point string)
	DropAck   func() bool
	FlipInput func(b []byte)
}

// Runner is one runner process: its configuration, its locked state, its one connection.
type Runner struct {
	Cfg         Config
	Info        Info
	Store       *record.Store
	Client      *Client
	Out         io.Writer
	Now         func() time.Time
	MountInfo   string
	CgroupProcs string
	Hooks       Hooks
	Host        MacHost
	expiry      time.Time
	tools       []wire.Tool
	st          record.State
}

func (r *Runner) logf(format string, args ...any) {
	fmt.Fprintf(r.Out, r.Now().UTC().Format(time.RFC3339)+" "+format+string(rune(10)), args...)
}

func (r *Runner) hold(point string) {
	if r.Hooks.Hold != nil {
		r.Hooks.Hold(point)
	}
}

// save writes the current slot or reports why the runner must stop in place.
func (r *Runner) save() error {
	r.st.ConnID = r.Cfg.ConnID
	if err := r.Store.Save(r.st); err != nil {
		return fmt.Errorf("runner: the slot record cannot be written, stopping in place: %w", err)
	}
	return nil
}
