package sourcedriver

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// git returns a builder of one Git argv with the fixed prefix and the given repository flags.
func (d *driver) git(repo ...string) func(args ...string) []string {
	return func(args ...string) []string {
		argv := append([]string{d.ps.Git}, gitPrefix...)
		return append(append(argv, repo...), args...)
	}
}

// child is one Git process with bounded diagnostics.
type child struct {
	step           string
	cmd            *exec.Cmd
	stdout, stderr *bounded
}

func (d *driver) child(step string, argv []string) *child {
	c := &child{step: step, cmd: exec.CommandContext(d.ctx, argv[0], argv[1:]...),
		stdout: &bounded{cap: DiagnosticCap}, stderr: &bounded{cap: DiagnosticCap}}
	c.cmd.Env = d.env
	c.cmd.Dir = d.ps.Tmp
	c.cmd.Stdout, c.cmd.Stderr = c.stdout, c.stderr
	return c
}

// settle records the child's bytes and turns a failure or a truncation into the step's error.
func (d *driver) settle(c *child, err error) error {
	d.rep.Diagnostics = append(d.rep.Diagnostics, ChildBytes{Step: c.step, Stdout: c.stdout.total, Stderr: c.stderr.total})
	switch {
	case err != nil:
		return fmt.Errorf("%s: %v: %s", c.step, err, strings.TrimSpace(string(c.stderr.buf)))
	case c.stdout.truncated() || c.stderr.truncated():
		return fmt.Errorf("%s: diagnostics truncated past %d bytes", c.step, DiagnosticCap)
	}
	return nil
}

func (d *driver) run(step string, stdin io.Reader, argv []string) error {
	_, err := d.output(step, stdin, argv)
	return err
}

func (d *driver) output(step string, stdin io.Reader, argv []string) (string, error) {
	c := d.child(step, argv)
	c.cmd.Stdin = stdin
	if err := d.settle(c, c.cmd.Run()); err != nil {
		return "", err
	}
	return string(c.stdout.buf), nil
}

// pipe runs the exporter and the importer with the pack stream between them inside this
// process, never captured as diagnostics.
func (d *driver) pipe(exportArgv []string, input string, importArgv []string) error {
	exp, imp := d.child("export pinned history", exportArgv), d.child("import without refs", importArgv)
	pr, pw := io.Pipe()
	pack := &counter{w: pw}
	exp.cmd.Stdin, exp.cmd.Stdout = strings.NewReader(input), pack
	imp.cmd.Stdin = pr
	if err := imp.cmd.Start(); err != nil {
		return d.settle(imp, err)
	}
	impDone := make(chan error, 1)
	go func() {
		err := imp.cmd.Wait()
		_ = pr.CloseWithError(io.ErrClosedPipe) // an importer that stops reading releases the exporter
		impDone <- err
	}()
	expErr := exp.cmd.Run()
	_ = pw.CloseWithError(expErr)
	impErr := <-impDone
	d.rep.PackBytes = pack.n
	// When one side fails, the other usually fails because of it (a broken pipe, an early end
	// of the stream): both are named, so the side that failed first is always in the error.
	return errors.Join(d.settle(exp, expErr), d.settle(imp, impErr))
}
