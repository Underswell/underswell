package sourcedriver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// uw-land is the project writer and the landing addendum ("Import, ancestry and conditional
// update", the option B). It runs in an engine-owned one-shot container of the sandbox image with
// the project volume writable at /destination and the retained candidate volume read-only at
// /candidate: no shell, network, session, credentials or Docker socket. Closed input, as
// uw-target-read: three validated flags. It runs this package's raw metadata validation on both
// repositories first, then exactly the addendum's table with the fixed prefix and environment. Its
// only result is one line on stdout: "updated", or one code of a closed set, followed by the
// observed target commit where it has one. The engine's 60 s deadline bounds the whole run; each
// child's diagnostics are bounded by DiagnosticCap.

// CandidatePin is the retained candidate's only ref: R1's PinnedRef. The sandbox package names this
// same constant.
const CandidatePin = "refs/heads/uw-accepted"

// LandPaths are the writer's locations in its container.
type LandPaths struct {
	Destination string // the project repository, writable
	Candidate   string // the retained candidate repository, read only
	Tmp         string // the /tmp tmpfs, the children's working directory
	Git         string // the git executable
}

// LandContainerPaths are the fixed paths: /destination/repository.git and /candidate/commit.git.
var LandContainerPaths = LandPaths{Destination: "/destination/repository.git", Candidate: "/candidate/commit.git", Tmp: "/tmp", Git: "git"}

// LandArgs are the writer's three validated flags, all from the settled decision.
type LandArgs struct {
	TargetRef string // the configured full branch, refs/heads/<branch>
	Old, New  string // the expected old commit and the approved final commit
}

// The writer's closed set of results. Updated is the only success. The refusals before the update
// are known: nothing was written to a ref. A failure that may pass (a child that could not run or
// was stopped, a truncation, a failed import) and an update whose outcome is not known
// (update-uncertain) are retryable: the engine settles nothing for them.
const (
	LandUpdated                  = "updated"
	LandCodeArguments            = CodeArguments               // an argument other than the three validated flags
	LandCodeMetadata             = CodeMetadata                // the raw validation refused the destination
	LandCodeCandidateMetadata    = "candidate-metadata"        // the raw validation refused the candidate
	LandCodeNotBare              = "not-bare"                  // a repository is not bare
	LandCodeSymbolicTarget       = CodeSymbolicTarget          // the target ref is a symbolic ref
	LandCodeTargetUnreadable     = CodeTargetUnreadable        // the target ref is missing or names no commit
	LandCodeTargetMoved          = "target-moved"              // the target is not at OLD, with the observed commit
	LandCodeCandidatePin         = "candidate-pin"             // the pin is not NEW, or not the candidate's only ref
	LandCodeCandidateCommit      = "candidate-commit"          // NEW is not a commit of the candidate
	LandCodeNotFastForward       = "not-fast-forward"          // OLD is not an ancestor of NEW
	LandCodeUpdateRefused        = "update-refused"            // the expected-old update failed and the target moved, with the observed commit
	LandCodeCandidateObjects     = "candidate-objects-invalid" // the candidate's objects failed the import's own check
	LandCodeImportFailed         = "import-failed"             // the pack producer or the importer failed (retryable)
	LandCodeDiagnosticsTruncated = CodeDiagnosticsTruncated    // a child wrote more than DiagnosticCap on a stream (retryable)
	LandCodeFailed               = CodeFailed                  // a child could not run, or the run was stopped (retryable)
	LandCodeUpdateUncertain      = "update-uncertain"          // the update's outcome is not known (retryable)
	LandCodePackOverLimit        = "pack-over-limit"           // the pack passed LandPackLimit (retryable)
)

// LandPackLimit is the one limit on the pack the writer writes into /tmp, judged from its own byte
// count: at most half of the 512 MiB tmpfs, so that the pack and its index fit.
const LandPackLimit = 256 << 20

// landPackLimit is LandPackLimit, as a variable so that the package's own checks can lower it.
var landPackLimit int64 = LandPackLimit

// LandRefusals are the known refusals, LandRetryable the codes that settle nothing.
var (
	LandRefusals  = []string{LandCodeMetadata, LandCodeCandidateMetadata, LandCodeNotBare, LandCodeSymbolicTarget, LandCodeTargetUnreadable, LandCodeTargetMoved, LandCodeCandidatePin, LandCodeCandidateCommit, LandCodeNotFastForward, LandCodeUpdateRefused, LandCodeCandidateObjects}
	LandRetryable = []string{LandCodePackOverLimit, LandCodeImportFailed, LandCodeDiagnosticsTruncated, LandCodeFailed, LandCodeUpdateUncertain}
)

// LandResult is the writer's result: Code, the observed target commit for target-moved and
// update-refused, and the failed step for the writer's own diagnostics (never parsed). Lock is the
// path of a REF.lock the landing found and did not touch. Removals are the leftovers of a failed
// destination import.
type LandResult struct {
	Code, Observed, Step, Lock string
	Removals                   []Removal
}

func landFailure(step, code string) LandResult { return LandResult{Code: code, Step: step} }

const (
	oldFlag = "--old="
	newFlag = "--new="
)

// ParseLandArgs accepts exactly --target-ref=refs/heads/<branch>, --old=<commit> and
// --new=<commit>, each once, in any order, with OLD different from NEW. An error never quotes a
// value.
func ParseLandArgs(args []string) (LandArgs, error) {
	var a LandArgs
	seen := map[string]bool{}
	for _, arg := range args {
		flag, value, _ := strings.Cut(arg, "=")
		if seen[flag] {
			return LandArgs{}, errors.New("uw-land accepts each flag once")
		}
		seen[flag] = true
		switch flag + "=" {
		case refFlag:
			a.TargetRef = value
		case oldFlag:
			a.Old = value
		case newFlag:
			a.New = value
		default:
			return LandArgs{}, errors.New("uw-land accepts only --target-ref, --old and --new")
		}
	}
	switch {
	case len(seen) != 3:
		return LandArgs{}, errors.New("uw-land needs --target-ref, --old and --new")
	case !ValidTargetRef(a.TargetRef):
		return LandArgs{}, errors.New("--target-ref is not a full refs/heads/<branch> ref")
	case !commitPattern.MatchString(a.Old) || !commitPattern.MatchString(a.New):
		return LandArgs{}, errors.New("--old and --new must be full lower-case commit ids")
	case a.Old == a.New:
		return LandArgs{}, errors.New("--old and --new are the same commit")
	}
	return a, nil
}

// Land lands NEW on the destination's target ref from OLD, once. Every step before the update
// writes no ref; the update is the addendum's expected-old update and is never repeated.
func Land(ctx context.Context, ps LandPaths, a LandArgs, env []string) LandResult {
	if err := ValidateSource(ps.Destination); err != nil {
		return landFailure("validate destination metadata", LandCodeMetadata)
	}
	if err := ValidateSource(ps.Candidate); err != nil {
		return landFailure("validate candidate metadata", LandCodeCandidateMetadata)
	}
	d := &driver{ctx: ctx, ps: Paths{Tmp: ps.Tmp, Git: ps.Git}, env: env}
	dst, cand := d.git("--git-dir="+ps.Destination), d.git("--git-dir="+ps.Candidate)
	for _, repo := range []func(...string) []string{dst, cand} {
		if out, r := d.landOutput("bare check", repo("rev-parse", "--is-bare-repository")); r.Code != "" {
			return r
		} else if out != "true\n" {
			return landFailure("bare check", LandCodeNotBare)
		}
	}
	if r := d.landTarget(dst, a); r.Code != "" {
		return r
	}
	if r := d.landCandidate(cand, ps.Candidate, a); r.Code != "" {
		return r
	}
	if r := d.importObjects(cand, dst, ps.Destination, a); r.Code != "" {
		return r
	}
	exit, r := d.landStep("require fast-forward lineage", dst("merge-base", "--is-ancestor", a.Old, a.New))
	switch {
	case r.Code != "":
		return r
	case exit == 1:
		return landFailure("require fast-forward lineage", LandCodeNotFastForward)
	case exit != 0:
		return landFailure("require fast-forward lineage", LandCodeFailed)
	}
	return d.landUpdate(dst, ps.Destination, a)
}

// landTarget refuses a symbolic, unreadable or moved target (the first three rows).
func (d *driver) landTarget(dst func(...string) []string, a LandArgs) LandResult {
	exit, r := d.landStep("reject symbolic target", dst("symbolic-ref", "-q", a.TargetRef))
	switch {
	case r.Code != "":
		return r
	case exit == 0:
		return landFailure("reject symbolic target", LandCodeSymbolicTarget)
	case exit != 1:
		return landFailure("reject symbolic target", LandCodeTargetUnreadable)
	}
	commit, r := d.landCommit("trusted target read", dst("show-ref", "--verify", "--hash", a.TargetRef))
	switch {
	case r.Code != "":
		return r
	case commit == "":
		return landFailure("trusted target read", LandCodeTargetUnreadable)
	case commit != a.Old:
		return LandResult{Code: LandCodeTargetMoved, Observed: commit, Step: "trusted target read"}
	}
	return LandResult{}
}

// landCandidate checks the retained pin (exactly NEW, the only ref) and that NEW is a commit.
func (d *driver) landCandidate(cand func(...string) []string, repo string, a LandArgs) LandResult {
	pin, r := d.landCommit("check retained pin", cand("show-ref", "--verify", "--hash", CandidatePin))
	if r.Code != "" {
		return r
	}
	if refs, err := refNames(repo); pin != a.New || err != nil || len(refs) != 1 || refs[0] != CandidatePin {
		return landFailure("check retained pin", LandCodeCandidatePin)
	}
	exit, r := d.landStep("validate commit", cand("cat-file", "-e", a.New+"^{commit}"))
	switch {
	case r.Code != "":
		return r
	case exit != 0:
		return landFailure("validate commit", LandCodeCandidateCommit)
	}
	return LandResult{}
}

// landStep runs one child and returns its exit status, or a failure that ends the landing.
func (d *driver) landStep(step string, argv []string) (int, LandResult) {
	exit, r := d.readStep(step, argv)
	return exit, LandResult{Code: r.Code, Step: r.Step}
}

// landOutput runs one child that must succeed and returns its stdout.
func (d *driver) landOutput(step string, argv []string) (string, LandResult) {
	c := d.child(step, argv)
	exit, r := d.finish(c, c.cmd.Run())
	switch {
	case r.Code != "":
		return "", LandResult{Code: r.Code, Step: r.Step}
	case exit != 0:
		return "", landFailure(step, LandCodeFailed)
	}
	return string(c.stdout.buf), LandResult{}
}

// landCommit runs a show-ref read: one full commit and LF, or "" for a missing or malformed ref.
func (d *driver) landCommit(step string, argv []string) (string, LandResult) {
	c := d.child(step, argv)
	exit, r := d.finish(c, c.cmd.Run())
	if r.Code != "" {
		return "", LandResult{Code: r.Code, Step: r.Step}
	}
	out := string(c.stdout.buf)
	if exit != 0 || len(out) != 41 || out[40] != '\n' || !commitPattern.MatchString(out[:40]) {
		return "", LandResult{}
	}
	return out[:40], LandResult{}
}

// refNames lists every ref of a repository the raw validation accepted, loose and packed, from its
// metadata without running Git.
func refNames(repo string) ([]string, error) {
	names := map[string]bool{}
	err := filepath.WalkDir(filepath.Join(repo, "refs"), func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(repo, path)
		names[filepath.ToSlash(rel)] = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	packed, err := os.ReadFile(filepath.Join(repo, "packed-refs"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, line := range strings.Split(string(packed), "\n") {
		if _, name, ok := strings.Cut(line, " "); ok && !strings.HasPrefix(line, "#") {
			names[name] = true
		}
	}
	var list []string
	for name := range names {
		list = append(list, name)
	}
	return list, nil
}

// LandMain is uw-land. It prints exactly one line on stdout: "updated" (exit 0), or a code and,
// for target-moved and update-refused, the observed commit (exit 1; exit 2 for a bad argument,
// before any Git command). stderr names the failed step only.
func LandMain(args []string, ps LandPaths, path string, stdout, stderr io.Writer) int {
	a, err := ParseLandArgs(args)
	if err != nil {
		fmt.Fprintln(stdout, LandCodeArguments)
		fmt.Fprintln(stderr, "uw-land: accepts only --target-ref=<ref>, --old=<commit> and --new=<commit>, each once")
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), LandLimit)
	defer cancel()
	r := Land(ctx, ps, a, FixedEnv(path))
	switch {
	case r.Code == LandUpdated:
		fmt.Fprintln(stdout, LandUpdated)
		return 0
	case r.Observed != "":
		fmt.Fprintln(stdout, r.Code, r.Observed)
	default:
		fmt.Fprintln(stdout, r.Code)
	}
	for _, rm := range r.Removals {
		fmt.Fprintf(stderr, "uw-land: %s\n", rm.Line())
	}
	fmt.Fprintf(stderr, "uw-land: %s: %s\n", r.Step, r.Code)
	if r.Lock != "" {
		// The path alone, last: the engine records it only as exactly the lock it derives itself.
		fmt.Fprintf(stderr, "uw-land: the lock on the next line exists; it is left for the owner\n%s\n", r.Lock)
	}
	return 1
}
