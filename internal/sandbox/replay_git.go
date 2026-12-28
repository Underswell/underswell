package sandbox

// Lanes delivery B [isolation]: a rebuilt candidate is the source candidate's commits replayed in order onto the new
// head, with no model. The replay runs in the rebuild attempt's worktree, checked out at the new head; the source's
// objects come from its landing repository, mounted read-only. Each replayed commit keeps its author and message; its
// committer is fixed.

// The replay's fixed committer, and the ref that holds the source candidate in the worktree during the replay only.
const (
	ReplayCommitterName  = "Underswell rebuild"
	ReplayCommitterEmail = "rebuild@underswell.invalid"
	ReplayRef            = "refs/uw/rebuild-source"
)

// ReplayResult is a replay's outcome: the rebuilt candidate, or the paths of the first conflict (then nothing was
// replayed: the worktree is back at the head).
type ReplayResult struct {
	Commit    string
	Conflicts []string
}

func replayFetchArgv(landingRepo string) []string {
	return join(noHooks, []string{"fetch", "--no-tags", "--no-write-fetch-head", "--no-recurse-submodules", landingRepo, "+" + PinnedRef + ":" + ReplayRef})
}

func replayPickArgv(oldBase, final string) []string {
	return join(noHooks, []string{"-c", "user.name=" + ReplayCommitterName, "-c", "user.email=" + ReplayCommitterEmail, "-c", "commit.gpgsign=false",
		"cherry-pick", "--keep-redundant-commits", oldBase + ".." + final})
}

func replayRevArgv(rev string) []string {
	return join(noHooks, []string{"rev-parse", "--verify", rev + "^{commit}"})
}

func replayCountArgv(from, to string) []string {
	return join(noHooks, []string{"rev-list", "--count", from + ".." + to})
}

func replayAncestorArgv(a, b string) []string {
	return join(noHooks, []string{"merge-base", "--is-ancestor", a, b})
}

func replayConflictsArgv() []string {
	return join(noHooks, []string{"diff", "--name-only", "--diff-filter=U", "-z"})
}

func replayAbortArgv() []string { return join(noHooks, []string{"cherry-pick", "--abort"}) }

func replayDropRefArgv() []string { return join(noHooks, []string{"update-ref", "-d", ReplayRef}) }
