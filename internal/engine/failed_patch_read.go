package engine

import (
	"context"
	"fmt"
	"strings"

	"underswell/internal/redact"
	"underswell/internal/sandbox"
)

// patchGit runs one git read in the sandbox through the bounded exec path, with git's fixed environment: a read that times out
// or exits non-zero is an error.
func (e *Engine) patchGit(ctx context.Context, a *attempt, args ...string) (sandbox.ExecResult, error) {
	argv := append([]string{"git", "--no-pager", "--literal-pathspecs", "-c", "core.quotepath=false"}, args...)
	res, err := e.cfg.Sandboxes.ExecBounded(ctx, a.sb, sandbox.ExecSpec{Argv: argv, Env: patchEnv(), Timeout: patchTimeout, Cap: patchReadBytes})
	switch {
	case err != nil:
	case res.TimedOut:
		err = fmt.Errorf("timed out after %v", patchTimeout)
	case res.ExitCode != 0:
		err = fmt.Errorf("git %s: exit code %d: %s", args[0], res.ExitCode, strings.TrimSpace(string(res.Stderr)))
	}
	return res, err
}

// failing says whether the attempt has failed or errored, or will at its settlement: the product's Explain said that
// its observation will not be made (readChange) or the run reported another model than its selection (checkReported).
// The patch is read only for such an attempt: a passing attempt runs no git and keeps nothing.
func (e *Engine) failing(a *attempt) bool {
	return a.reason != "" || a.errored || a.explained != nil || a.verdict.Model != "" && a.sel.model != "" && a.verdict.Model != a.sel.model
}

// readPatch reads the final commit's change against the attempt's base in the sandbox, for recordPatch to keep if the attempt
// fails. A read that fails is recorded as the entry's problem; it never fails or errors the attempt.
func (e *Engine) readPatch(ctx context.Context, a *attempt) {
	if a.sb == nil || a.finalCommit == "" || a.patch != nil || !e.failing(a) {
		return
	}
	pctx, cancel := detached(ctx)
	defer cancel()
	base, final := a.task.BaseCommit, a.finalCommit
	p := patchEntry{Base: base, Final: final, Omitted: []patchOmitted{}}
	a.patch = &p
	problem := func(err error) { p.Problem, _ = redact.Text(plain(err.Error())) }
	stat, err := e.patchGit(pctx, a, "diff", "--numstat", "-z", "--no-renames", base, final)
	if err != nil {
		problem(err)
		return
	}
	texts, listed := p.classify(string(stat.Stdout), stat.StdoutTotal > int64(len(stat.Stdout)))
	if len(listed) > 0 {
		paths := make([]string, len(listed))
		for i, o := range listed {
			paths[i] = o.Path
		}
		sizes, err := e.patchGit(pctx, a, append([]string{"ls-tree", "-l", "-z", final, "--"}, paths...)...)
		if err != nil {
			problem(err)
			return
		}
		p.list(listed, string(sizes.Stdout))
	}
	if len(texts) > 0 {
		diff, err := e.patchGit(pctx, a, append([]string{"diff", "--no-color", "--no-ext-diff", "--no-textconv", "--no-renames", base, final, "--"}, texts...)...)
		if err != nil {
			problem(err)
			return
		}
		p.Patch, p.Truncated = boundedPatch(string(diff.Stdout), diff.StdoutTotal > int64(len(diff.Stdout)))
	}
}
