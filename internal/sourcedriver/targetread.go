package sourcedriver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
)

// uw-target-read is the trusted task-start target read. It runs in a single-use container of the
// same image as uw-source, with only the project volume mounted read-only at /destination. It takes
// the same two validated flags, runs uw-source's raw metadata validation (this package's
// ValidateSource, not a copy), then the three suffixes with the fixed prefix and environment. Its
// only result is one line on stdout: the target's full commit, or one code of a closed set.

// TargetReadPaths are the reader's locations in its container: the project repository at the fixed
// destination path, read only, and the /tmp tmpfs. The reader has no work tree.
var TargetReadPaths = Paths{Source: "/destination/repository.git", Tmp: "/tmp", Git: "git"}

// The closed set of failure codes. The engine accepts nothing else.
const (
	CodeArguments            = "arguments"             // an argument other than the two validated flags
	CodeMetadata             = "metadata"              // the raw metadata validation refused the repository
	CodeSymbolicTarget       = "symbolic-target"       // the target ref is a symbolic ref
	CodeTargetUnreadable     = "target-unreadable"     // the target ref is missing or does not name one commit
	CodeBaseMissing          = "base-missing"          // the base is not a commit of the project
	CodeDiagnosticsTruncated = "diagnostics-truncated" // a child wrote more than DiagnosticCap on a stream
	CodeFailed               = "failed"                // a child could not run, or the read was stopped
)

// ReadCodes lists every failure code, in a fixed order.
var ReadCodes = []string{CodeArguments, CodeMetadata, CodeSymbolicTarget, CodeTargetUnreadable, CodeBaseMissing, CodeDiagnosticsTruncated, CodeFailed}

var readCodePattern = regexp.MustCompile(`^[a-z]+(-[a-z]+)*$`)

// TargetRead is the reader's result: Commit on success, else Code.
type TargetRead struct {
	Commit string
	Code   string
	Step   string // the step that failed, for the reader's own diagnostics; never parsed
	// Path is the refused path of a metadata refusal for one unexpected entry, relative to the
	// repository and within ValidRefusedPath, or "".
	Path string
}

func readFailure(step, code string) TargetRead { return TargetRead{Code: code, Step: step} }

// ReadTarget reads a.TargetRef in ps.Source and checks that a.Base is a commit there. It never
// writes to the project.
func ReadTarget(ctx context.Context, ps Paths, a Args, env []string) TargetRead {
	if err := ValidateSource(ps.Source); err != nil {
		r := readFailure("validate source metadata", CodeMetadata)
		r.Path = refusedPath(err)
		return r
	}
	d := &driver{ctx: ctx, ps: ps, env: env}
	repo := d.git("--git-dir=" + ps.Source)

	// symbolic-ref -q exits 1 for a direct ref: that is the only accepted result.
	exit, r := d.readStep("reject symbolic target", repo("symbolic-ref", "-q", a.TargetRef))
	switch {
	case r.Code != "":
		return r
	case exit == 0:
		return readFailure("reject symbolic target", CodeSymbolicTarget)
	case exit != 1:
		return readFailure("reject symbolic target", CodeTargetUnreadable)
	}

	c := d.child("trusted target read", repo("show-ref", "--verify", "--hash", a.TargetRef))
	exit, r = d.finish(c, c.cmd.Run())
	if r.Code != "" {
		return r
	}
	out := string(c.stdout.buf)
	if exit != 0 || len(out) != 41 || out[40] != '\n' || !commitPattern.MatchString(out[:40]) {
		return readFailure("trusted target read", CodeTargetUnreadable)
	}
	commit := out[:40]

	if exit, r = d.readStep("validate pinned object", repo("cat-file", "-e", a.Base+"^{commit}")); r.Code != "" {
		return r
	} else if exit != 0 {
		return readFailure("validate pinned object", CodeBaseMissing)
	}
	return TargetRead{Commit: commit}
}

// readStep runs one Git child and returns its exit status, or a failure that ends the read.
func (d *driver) readStep(step string, argv []string) (int, TargetRead) {
	c := d.child(step, argv)
	return d.finish(c, c.cmd.Run())
}

// finish turns a finished child into its exit status. A child that could not run or was stopped,
// a stopped read, and diagnostics past the cap are failures whatever the exit status.
func (d *driver) finish(c *child, err error) (int, TargetRead) {
	var exitErr *exec.ExitError
	switch {
	case d.ctx.Err() != nil:
		return -1, readFailure(c.step, CodeFailed)
	case c.stdout.truncated() || c.stderr.truncated():
		return -1, readFailure(c.step, CodeDiagnosticsTruncated)
	case err == nil:
		return 0, TargetRead{}
	case errors.As(err, &exitErr) && exitErr.Exited():
		return exitErr.ExitCode(), TargetRead{}
	}
	return -1, readFailure(c.step, CodeFailed)
}

// ReadMain is uw-target-read. It prints exactly one line on stdout: the target's commit (exit 0)
// or a failure code (exit 1; exit 2 for a bad argument, before any Git command). stderr names the
// failed step only; nothing the repository wrote is printed.
func ReadMain(args []string, ps Paths, path string, stdout, stderr io.Writer) int {
	a, err := ParseArgs(args)
	if err != nil {
		fmt.Fprintln(stdout, CodeArguments)
		fmt.Fprintln(stderr, "uw-target-read: accepts only --base=<commit> and --target-ref=<ref>, each once")
		return 2
	}
	r := ReadTarget(context.Background(), ps, a, FixedEnv(path))
	if r.Code != "" {
		fmt.Fprintln(stdout, r.Code)
		if r.Path != "" {
			// The one line the runner takes the path from.
			fmt.Fprintf(stderr, "uw-target-read: %s: %s: unexpected metadata %s\n", r.Step, r.Code, r.Path)
			return 1
		}
		fmt.Fprintf(stderr, "uw-target-read: %s: %s\n", r.Step, r.Code)
		return 1
	}
	fmt.Fprintln(stdout, r.Commit)
	return 0
}
