package product

import (
	"fmt"
	"slices"

	"underswell/internal/sandbox"
)

// StartStep is set by a product whose containers need one approved command run in them as soon as
// they are up, before anything else uses them. It gives the name of that command and nothing else:
// the argv and the bounds come from the owner's list, never from the product, which keeps the
// product out of that choice. nil runs none, and a product without a start step is run exactly as
// it was before this field existed.
type StartStep struct {
	Command string // the owner's name of the command in the approved list
}

// StartSpec is a start step resolved against the owner's list: the name, and the bounded exec the
// engine runs, made of the registry's argv, the core's environment and the owner's bounds.
type StartSpec struct {
	Name string
	Exec sandbox.ExecSpec
}

// StartSpec resolves p's start step. ok is false, with no error, when p has none. An error means
// the named command is not one the owner approved by name, or that his list gives it no bounds;
// Check refuses such a product, so a composed engine never sees one.
func (p Product) StartSpec() (spec StartSpec, ok bool, err error) {
	if p.StartStep == nil {
		return StartSpec{}, false, nil
	}
	name := p.StartStep.Command
	c, found := approvedCommand(name)
	switch {
	case !found:
		return StartSpec{}, false, fmt.Errorf("start step %q is not a command the owner approved by name", name)
	case c.Timeout <= 0 || c.OutputCap <= 0:
		return StartSpec{}, false, fmt.Errorf("start step %q: the owner's list gives it no timeout and output cap", name)
	}
	return StartSpec{Name: c.Name, Exec: sandbox.ExecSpec{
		Argv: slices.Clone(c.Argv), Env: Env(), Timeout: c.Timeout, Cap: c.OutputCap,
	}}, true, nil
}

// Failed is nil when the start step passed. A start that could not be run, timed out, exited
// non-zero or had its output truncated is a failed start, never a pass. The error is one fixed line
// made of fixed words and the command's name: no standard output, no standard error, no exit number
// and no error text of the run is in it, so nothing the command printed can reach a record.
func (s StartSpec) Failed(res sandbox.ExecResult, err error) error {
	switch {
	case err != nil:
		return s.fail("it could not be run")
	case res.TimedOut:
		return s.fail("it timed out")
	case res.ExitCode != 0:
		return s.fail("it exited non-zero")
	case res.StdoutTotal > int64(len(res.Stdout)) || res.StderrTotal > int64(len(res.Stderr)):
		return s.fail("its output was truncated")
	}
	return nil
}

func (s StartSpec) fail(why string) error {
	return fmt.Errorf("start step %q failed: %s", s.Name, why)
}
