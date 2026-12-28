package sandbox

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// The lock-commit helper's commands [isolation]: git plumbing only, on a repository the agent controls, so no hook,
// filter, monitor, replace ref or transport; the commit is made from a private index and moves HEAD with the old value
// checked; the author and the committer are fixed.
const (
	LockCommitterName  = "Underswell prepare"
	LockCommitterEmail = "prepare@underswell.invalid"
	// LockMaxBytes is the largest lock the helper reads.
	LockMaxBytes = 16 << 20
)

var (
	nl, nul       = string(rune(10)), string(rune(0))
	lockShaFormat = regexp.MustCompile("^[0-9a-f]{64}$")
	// lockSizeFormat is a size as stat prints it: plain digits, no leading zero, at most 8.
	lockSizeFormat = regexp.MustCompile("^[1-9][0-9]{0,7}$")
	// lockIdent is an author or committer line: the fixed identity, a plain decimal time and a signed four digit zone.
	lockIdent = regexp.MustCompile("^(author|committer) " + regexp.QuoteMeta(LockCommitterName+" <"+LockCommitterEmail+">") + " (0|[1-9][0-9]{0,17}) [+-][0-9]{4}$")
)

// LockInput is what the engine knows before the helper runs: the agent's final commit, and the lock's sha256 and git blob id
// from the dependency-lock ledger entry.
type LockInput struct {
	Head, SHA256, Blob string
	Env                []string // the helper's extra environment: nothing, or LockEnvGitGlobal (checkLockEnv)
}

// LockResult is the lock commit and its tree.
type LockResult struct{ Commit, Tree string }

func (in LockInput) validate() error {
	if !commitPattern.MatchString(in.Head) || !commitPattern.MatchString(in.Blob) || !lockShaFormat.MatchString(in.SHA256) {
		return errors.New("lock commit: the head, the blob id and the sha256 must be a 40, a 40 and a 64 character lower-case digest")
	}
	return checkLockEnv(in.Env)
}

// LockMessage is the lock commit's message: it names the lock's sha256.
func LockMessage(sha string) string { return "Underswell prepare: package-lock.json sha256 " + sha }

// lockPaths are the places the helper works in (a proof points them at a directory).
type lockPaths struct{ Source, Copy, Work, Index string }

var realLockPaths = lockPaths{Source: LockSourcePath, Copy: "/tmp/uw-lock.json", Work: WorkDir, Index: "/tmp/uw-lock.index"}

func (p lockPaths) git(args ...string) []string {
	return join(noHooks, []string{"-c", "core.fsmonitor=false",
		"-c", "user.name=" + LockCommitterName, "-c", "user.email=" + LockCommitterEmail,
		"-c", "core.useReplaceRefs=false", "-c", "protocol.allow=never"}, args)
}

// private runs git on the private index, so the agent's own index is never read into the commit.
func (p lockPaths) private(args ...string) []string {
	return join([]string{"env", "GIT_INDEX_FILE=" + p.Index}, p.git(args...))
}

func (p lockPaths) head() []string         { return p.git("rev-parse", "--verify", "HEAD^{commit}") }
func (p lockPaths) kind() []string         { return []string{"stat", "-c", "%F %s", p.Source} }
func (p lockPaths) take() []string         { return []string{"cp", "--", p.Source, p.Copy} }
func (p lockPaths) sum(f string) []string  { return []string{"sha256sum", "--", f} }
func (p lockPaths) blob() []string         { return p.git("hash-object", "-w", "--no-filters", "--", p.Copy) }
func (p lockPaths) seed(c string) []string { return p.private("read-tree", c) }
func (p lockPaths) put(blob string) []string {
	return p.private("update-index", "--add", "--cacheinfo", "100644,"+blob+","+LockFile)
}
func (p lockPaths) tree() []string { return p.private("write-tree") }
func (p lockPaths) commit(tree, head, sha string) []string {
	return p.git("commit-tree", tree, "-p", head, "-m", LockMessage(sha))
}
func (p lockPaths) cat(c string) []string { return p.git("cat-file", "commit", c) }
func (p lockPaths) diff(head, c string) []string {
	return p.git("diff-tree", "--no-renames", "-r", "-z", "--raw", "--no-abbrev", head, c)
}
func (p lockPaths) move(head, c string) []string {
	return p.git("update-ref", "-m", "underswell lock commit", "HEAD", c, head)
}
func (p lockPaths) write() []string {
	return []string{"cp", "--remove-destination", "-T", "--", p.Copy, p.Work + "/" + LockFile}
}
func (p lockPaths) index(c string) []string { return p.git("read-tree", c) }
func (p lockPaths) clean(c string) []string {
	return p.git("diff-index", "--cached", "--name-only", "-z", c)
}

// lockLine is the one line of an answer that ends in one newline.
func lockLine(out string) (string, bool) {
	l, ok := strings.CutSuffix(out, nl)
	return l, ok && !strings.Contains(l, nl)
}

// lockSum reads a sha256sum answer for file: one line, the digest, two spaces, the file.
func lockSum(out, file string) (string, error) {
	l, ok := lockLine(out)
	d, f, found := strings.Cut(l, "  ")
	if !ok || !found || f != file || !lockShaFormat.MatchString(d) {
		return "", fmt.Errorf("unexpected sha256sum answer %q", clip(out))
	}
	return d, nil
}

func clip(s string) string {
	if len(s) > 120 {
		return s[:120] + "..."
	}
	return s
}

// checkLockCommit reads the commit object back (git cat-file commit): the tree, the one parent, the fixed author and committer
// with a plain time and zone, and the one-line message, nothing else (no signature, no encoding line, no second parent).
func checkLockCommit(raw, tree, head, sha string) error {
	lines := strings.Split(raw, nl)
	if len(lines) != 7 || lines[0] != "tree "+tree || lines[1] != "parent "+head || lines[4] != "" || lines[5] != LockMessage(sha) || lines[6] != "" {
		return fmt.Errorf("the commit object is not the lock commit: %q", clip(raw))
	}
	for i, role := range []string{"author", "committer"} {
		if m := lockIdent.FindStringSubmatch(lines[2+i]); m == nil || m[1] != role {
			return fmt.Errorf("the %s line is not the fixed identity with a plain time: %q", role, lines[2+i])
		}
	}
	return nil
}

// checkLockDiff reads git diff-tree --raw -z between the agent's commit and the lock commit: exactly one record, whose modes,
// old object id and status agree: an addition (no old file), a change (a regular file before) or a type change (a link or a
// submodule before) of package-lock.json to a regular file holding blob.
func checkLockDiff(raw, blob string) error {
	fields := strings.Split(raw, nul)
	rec := regexp.MustCompile("^:(?:000000 100644 0{40} " + blob + " A|100(?:644|755) 100644 [0-9a-f]{40} " + blob + " M|(?:120000|160000) 100644 [0-9a-f]{40} " + blob + " T)$")
	if len(fields) != 3 || fields[1] != LockFile || fields[2] != "" || !rec.MatchString(fields[0]) {
		return fmt.Errorf("the lock commit does not change exactly %s to a regular file holding blob %s: %q", LockFile, blob, clip(raw))
	}
	return nil
}
