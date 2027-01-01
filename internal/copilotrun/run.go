package copilotrun

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// Run gives the program's exit code, or 125 when the launch or a copy failed.
func (l Launcher) Run(launch, model string) int {
	fail := func(why any) int { fmt.Fprintln(l.Stderr, "uw:", why); return 125 }
	v, err := Argv(launch, model)
	if err != nil {
		return fail(err)
	}
	b, _ := os.ReadFile(l.TokenPath)
	token := bytes.TrimSpace(b)
	if len(token) == 0 {
		return fail("copilot is not signed in")
	}
	if err := syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{}); err != nil {
		return fail(err)
	}
	out, errs := &cutter{to: l.Stdout, token: token}, &cutter{to: l.Stderr, token: token}
	c := exec.Command(l.Program, v[1:]...)
	c.Env = Env(l.Proxy, string(token))
	c.Stdin, c.Stdout, c.Stderr, c.WaitDelay = l.Stdin, out, errs, 10*time.Second
	err = c.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		out.flush(true)
		errs.flush(false)
		return fail(err)
	}
	code := c.ProcessState.ExitCode()
	if s, ok := c.ProcessState.Sys().(syscall.WaitStatus); ok && s.Signaled() {
		code = 128 + int(s.Signal())
	}
	out.flush(code != 0)
	errs.flush(false)
	l.end(code, &out.failed)
	if out.failed || errs.failed {
		return fail("the program's output could not be passed on")
	}
	return code
}
