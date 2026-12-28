package sourcedriver

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// uw-export, the in-container exporter: a separate read-only one-shot export of the project, after
// an authorized landing. It checks that the target ref is a direct ref at the requested settled
// landed commit, then streams `bundle create --quiet --version=2 - <ref>`, but only after checking
// the bundle's own header against that binding, so a concurrent later landing cannot substitute
// another revision. Only that header is buffered; no lock and no state are added.

// ExportContainerPaths are the exporter's paths in its container: the project read-only.
var ExportContainerPaths = Paths{Source: "/destination/repository.git", Tmp: "/tmp", Git: "git"}

// The exporter's result codes. A failed export may already have written part of the bundle.
const (
	ExportCodeSymbolicTarget   = CodeSymbolicTarget
	ExportCodeTargetUnreadable = CodeTargetUnreadable
	ExportCodeTargetMoved      = "target-moved"    // the ref is not at the requested commit
	ExportCodeHeaderMismatch   = "header-mismatch" // the bundle's header is not the binding: no byte forwarded
	ExportCodeFailed           = CodeFailed
)

// ExportCodes lists every code but success, in a fixed order.
var ExportCodes = []string{CodeArguments, CodeMetadata, ExportCodeSymbolicTarget, ExportCodeTargetUnreadable,
	ExportCodeTargetMoved, ExportCodeHeaderMismatch, CodeDiagnosticsTruncated, ExportCodeFailed}

// ExportArgs is the requested landed binding: the full target ref and its settled landed commit.
type ExportArgs struct{ TargetRef, Commit string }

// ExportResult is the export's outcome: Code empty for a complete bundle; Observed is the target's
// commit for target-moved.
type ExportResult struct {
	Code, Observed, Step string
	Shallow              []string // the commits of the project's shallow file, on success
}

// ExportShallowMax is the most commits the success line names.
const ExportShallowMax = 100

// shallowCommits are the commits of the project's shallow file, none without one. The bundle of
// such a project cannot be fetched without them.
func shallowCommits(repo string) ([]string, error) {
	b, err := os.ReadFile(filepath.Join(repo, "shallow"))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, err
	}
	ids := strings.Fields(string(b))
	if !shallowContent.Match(b) || len(ids) > ExportShallowMax {
		return nil, errors.New("shallow is not a short list of commits")
	}
	return ids, nil
}

const commitFlag = "--commit="

// ParseExportArgs accepts exactly --target-ref=refs/heads/<branch> and --commit=<commit>, each once,
// in any order. An error never quotes a value.
func ParseExportArgs(args []string) (ExportArgs, error) {
	var a ExportArgs
	seen := map[string]bool{}
	for _, arg := range args {
		flag, value, _ := strings.Cut(arg, "=")
		if seen[flag] {
			return ExportArgs{}, errors.New("uw-export accepts each flag once")
		}
		seen[flag] = true
		switch flag + "=" {
		case refFlag:
			a.TargetRef = value
		case commitFlag:
			a.Commit = value
		default:
			return ExportArgs{}, errors.New("uw-export accepts only --target-ref and --commit")
		}
	}
	switch {
	case len(seen) != 2:
		return ExportArgs{}, errors.New("uw-export needs --target-ref and --commit")
	case !ValidTargetRef(a.TargetRef):
		return ExportArgs{}, errors.New("--target-ref is not a full refs/heads/<branch> ref")
	case !commitPattern.MatchString(a.Commit):
		return ExportArgs{}, errors.New("--commit must be a full lower-case commit id")
	}
	return a, nil
}

func exportFailure(step, code string) ExportResult { return ExportResult{Code: code, Step: step} }

// Export writes the bundle of a.TargetRef to out. It never writes to the project.
func Export(ctx context.Context, ps Paths, a ExportArgs, env []string, out io.Writer) ExportResult {
	if err := ValidateSource(ps.Source); err != nil {
		return exportFailure("validate source metadata", CodeMetadata)
	}
	d := &driver{ctx: ctx, ps: ps, env: env}
	repo := d.git("--git-dir=" + ps.Source)
	exit, r := d.readStep("reject symbolic target", repo("symbolic-ref", "-q", a.TargetRef))
	switch {
	case r.Code != "":
		return exportFailure(r.Step, r.Code)
	case exit == 0:
		return exportFailure("reject symbolic target", ExportCodeSymbolicTarget)
	case exit != 1:
		return exportFailure("reject symbolic target", ExportCodeTargetUnreadable)
	}
	commit, lr := d.landCommit("trusted target read", repo("show-ref", "--verify", "--hash", a.TargetRef))
	switch {
	case lr.Code != "":
		return exportFailure(lr.Step, lr.Code)
	case commit == "":
		return exportFailure("trusted target read", ExportCodeTargetUnreadable)
	case commit != a.Commit:
		return ExportResult{Code: ExportCodeTargetMoved, Observed: commit, Step: "trusted target read"}
	}
	shallow, err := shallowCommits(ps.Source)
	if err != nil {
		return exportFailure("read shallow", CodeMetadata)
	}
	res := d.bundle(repo("bundle", "create", "--quiet", "--version=2", "-", a.TargetRef), a, out)
	if res.Code == "" {
		res.Shallow = shallow
	}
	return res
}

// bundle runs the bundle child and forwards its stdout only after its header is exactly the
// binding's: the version line, the one ref with its commit, and the empty line that ends the
// header. Any prerequisite, other ref, other commit or other version differs within those bytes.
func (d *driver) bundle(argv []string, a ExportArgs, out io.Writer) ExportResult {
	const step = "bundle create"
	want := []byte("# v2 git bundle\n" + a.Commit + " " + a.TargetRef + "\n\n")
	c := d.child(step, argv)
	c.cmd.Stdout = nil
	stream, err := c.cmd.StdoutPipe()
	if err == nil {
		err = c.cmd.Start()
	}
	if err != nil {
		return exportFailure(step, ExportCodeFailed)
	}
	// stop ends the child early. The stream is closed before Wait: a grandchild still writing to it
	// (pack-objects under bundle create) gets a broken pipe and releases the stderr it shares,
	// which Wait waits for.
	stop := func() {
		_ = c.cmd.Process.Kill()
		_ = stream.Close()
	}
	header := make([]byte, len(want))
	if _, err := io.ReadFull(stream, header); err != nil || !bytes.Equal(header, want) {
		stop()
		_ = c.cmd.Wait()
		return exportFailure(step, ExportCodeHeaderMismatch)
	}
	_, werr := out.Write(header)
	if werr == nil {
		_, werr = io.Copy(out, stream)
	}
	if werr != nil {
		stop()
	}
	exit, r := d.finish(c, c.cmd.Wait())
	switch {
	case werr != nil:
		return exportFailure(step, ExportCodeFailed)
	case r.Code != "":
		return exportFailure(r.Step, r.Code)
	case exit != 0:
		return exportFailure(step, ExportCodeFailed)
	}
	return ExportResult{}
}

// ExportMain is uw-export. It writes the bundle on stdout and exactly one line on stderr:
// "exported <commit> <ref>" (exit 0), with " shallow <commit>..." after it for a project that has
// a shallow file; a code and, for target-moved, the observed commit (exit 1);
// or "arguments" (exit 2, before any Git command).
func ExportMain(args []string, ps Paths, path string, stdout, stderr io.Writer) int {
	a, err := ParseExportArgs(args)
	if err != nil {
		fmt.Fprintln(stderr, CodeArguments)
		return 2
	}
	r := Export(context.Background(), ps, a, FixedEnv(path), stdout)
	switch {
	case r.Code == "":
		line := "exported " + a.Commit + " " + a.TargetRef
		if len(r.Shallow) > 0 {
			line += " shallow " + strings.Join(r.Shallow, " ")
		}
		fmt.Fprintln(stderr, line)
		return 0
	case r.Observed != "":
		fmt.Fprintln(stderr, r.Code, r.Observed)
	default:
		fmt.Fprintln(stderr, r.Code)
	}
	return 1
}
