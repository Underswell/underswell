package tdd

import "slices"

// GitCopyTo and GitSteps are the shared observer option (option A): every observer runs on a writable copy of the
// candidate in /tmp/uw-src that answers git. GitCopyTo is the copy (uw-test-observer leaves every .git out); GitSteps
// are three steps before the runner that make the copy a repository with one commit whose tree is the candidate's tree:
// init, add -A, and a commit with a fixed author, committer and date, so the commit is the same in the agent's phase
// and the verifier's. No hook runs; no system or global git configuration is read. Recorded limit: git rev-parse HEAD
// names that commit, not the candidate's.
const GitCopyTo = "--copy-to=/tmp/uw-src"

var gitSteps = []string{
	"--step=gitinit:6", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "/usr/bin/git", "init", "-q",
	"--step=gitadd:6", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "/usr/bin/git", "add", "-A",
	"--step=gitcommit:15", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=uw",
	"GIT_AUTHOR_EMAIL=uw@uw.invalid", "GIT_AUTHOR_DATE=1970-01-01T00:00:00Z", "GIT_COMMITTER_NAME=uw",
	"GIT_COMMITTER_EMAIL=uw@uw.invalid", "GIT_COMMITTER_DATE=1970-01-01T00:00:00Z", "/usr/bin/git", "commit", "-q",
	"--no-verify", "-m", "candidate",
}

// GitSteps is a copy of the three steps.
func GitSteps() []string { return slices.Clone(gitSteps) }
