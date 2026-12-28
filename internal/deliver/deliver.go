// Package deliver is uw-deliver, the one program that touches the registered folder of the simple
// installation. It runs in a container with no network that mounts the project volume read-only and
// the folder, once or as the composition's watch: it brings the landed commits of one branch from
// the volume into the folder's repository, names them refs/underswell/<branch>, and fast-forwards
// the branch only when that is safe. It never runs a hook, a filter or any other program the
// folder's configuration names, never rewrites history and never reads the network.
package deliver

import "strings"

// Paths are the driver's places. Owner is the uid that must own the folder's repository.
type Paths struct {
	Source string // the project's bare repository, mounted read-only
	Folder string // the registered folder, the only writable mount
	Tmp    string // the working directory of the Git commands on the volume
	Git    string // the Git program
	Owner  int
}

// ContainerPaths are the paths in the delivery container.
var ContainerPaths = Paths{Source: "/destination/repository.git", Folder: "/folder", Tmp: "/tmp", Git: "git"}

// The states of a delivery that reached the folder: the commit is refs/underswell/<branch> in
// every one of them; they say what became of the branch.
const (
	Forwarded = "forwarded" // the checked-out branch and its files moved; Detail is the old commit
	Moved     = "moved"     // the branch, not checked out, moved; Detail is the old commit
	Current   = "current"   // the branch was already at the commit
	Ahead     = "ahead"     // the branch holds the commit and more
	Diverged  = "diverged"  // the branch holds commits the volume does not
	Dirty     = "dirty"     // tracked files are changed or staged
	Elsewhere = "elsewhere" // another holder of the branch; Detail is worktree or rebase
	Unborn    = "unborn"    // the branch has no commit in the folder
	Filters   = "filters"   // the folder's configuration names a filter program, never run here
	Blocked   = "blocked"   // Git refused to change the work tree; Detail is its reason
)

// Result is one delivery: the state, the volume's commit and the state's detail.
type Result struct{ State, Commit, Detail string }

// Line is the one line uw-deliver prints for r.
func (r Result) Line() string {
	return strings.TrimSpace(r.State + " " + r.Commit + " " + r.Detail)
}

// Tracking is the ref the folder keeps for a branch of the volume.
func Tracking(ref string) string {
	return "refs/underswell/" + strings.TrimPrefix(ref, "refs/heads/")
}

// newline is the line end; the package writes no escape sequence.
const newline = string(rune(10))
