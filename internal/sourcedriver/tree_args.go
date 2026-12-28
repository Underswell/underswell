package sourcedriver

import (
	"strings"
)

// The tree mode of uw-target-read: at task creation and at each attempt the engine reads the build files of a project's
// base commit from its volume, read-only and with no network, before a model runs.
//
//	uw-target-read --tree=list --base=<commit>                   one line per file: <mode> <blob> <path>
//	uw-target-read --tree=read --base=<commit> --path=<p> ...    per file found: blob <size> <path>, LF, its bytes, LF

const (
	treeFlag = "--tree="
	pathFlag = "--path="

	// TreeModeList and TreeModeRead are the two modes.
	TreeModeList = "list"
	TreeModeRead = "read"

	// MaxTreePaths is the most paths one read takes; MaxTreeBlob the largest file it gives; TreeListCap and TreeReadCap
	// bound what each mode writes.
	MaxTreePaths = 64
	MaxTreeBlob  = 1 << 20
	TreeListCap  = 4 << 20
	TreeReadCap  = 8 << 20

	// CodeTreeTooLarge is the failure code of a listing or a read past its bound.
	CodeTreeTooLarge = "tree-too-large"
)

// TreeArgs are the tree mode's validated flags.
type TreeArgs struct {
	Mode, Base string
	Paths      []string
}

// IsTreeMode says whether args ask for the tree mode.
func IsTreeMode(args []string) bool { return len(args) > 0 && strings.HasPrefix(args[0], treeFlag) }

// ValidTreePath says whether p is a clean relative path of a file: no control character, no empty, "." or ".." element,
// no leading dash or slash.
func ValidTreePath(p string) bool {
	if p == "" || len(p) > 512 || p[0] == '/' || p[0] == '-' {
		return false
	}
	for _, r := range p {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	for _, e := range strings.Split(p, "/") {
		if e == "" || e == "." || e == ".." {
			return false
		}
	}
	return true
}
