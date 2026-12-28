package toolchain

import (
	"slices"
	"strings"
)

// nodeLocks are the Node lock files of the root, in precedence order (npm reads npm-shrinkwrap.json before package-lock.json), with the package manager each one names.
var nodeLocks = [][2]string{{"npm-shrinkwrap.json", "npm"}, {"package-lock.json", "npm"}, {"pnpm-lock.yaml", "pnpm"}, {"yarn.lock", "yarn"}}

// DetectNode gives the Node package manager of the start tree's root: npm, pnpm, yarn
// (classic) or yarn-berry, which yarnLock, the text of yarn.lock, tells by its __metadata block. Only a lock file
// names it, because the preparation installs exactly the locked set: a project without one is refused, and so are
// the lock files of two package managers.
func DetectNode(paths []string, yarnLock string) (Build, error) {
	var found []Build
	for _, l := range nodeLocks {
		if !slices.Contains(paths, l[0]) {
			continue
		}
		tool := l[1]
		if tool == "yarn" && strings.Contains(yarnLock, "__metadata:") {
			tool = "yarn-berry"
		}
		found = append(found, Build{"node", tool, l[0]})
	}
	if len(found) == 0 {
		return Build{}, &Refusal{"a Node lock file", "package-lock.json", 0, "the preparation installs the locked set: commit package-lock.json, pnpm-lock.yaml or yarn.lock"}
	}
	for _, b := range found[1:] {
		if b.Tool != found[0].Tool {
			return Build{}, &Refusal{"two package managers, " + found[0].Tool + " (" + found[0].File + ") and " + b.Tool, b.File, 1, "a project installs with one; remove the other's lock file"}
		}
	}
	return found[0], nil
}

// nodeLockOf is the lock file each package manager's project commits.
var nodeLockOf = map[string]string{"npm": "package-lock.json", "pnpm": "pnpm-lock.yaml", "yarn": "yarn.lock"}

// NodeNoLock is the refusal of a project without a lock file when its package.json names the package manager (npm, pnpm or
// yarn): the advice names that manager's lock file and no other.
func NodeNoLock(manager string) error {
	lock, ok := nodeLockOf[manager]
	if !ok {
		lock = "package-lock.json"
	}
	return &Refusal{"a Node lock file", lock, 0, "the preparation installs the locked set: commit " + lock}
}

// NodeLaterManager is the refusal of a pnpm or Yarn project: this release prepares npm projects only (package-lock.json), and
// pnpm and Yarn are not supported yet. name is the manager as the message says it, file the file or field that names it.
func NodeLaterManager(name, file string, line int) error {
	return &Refusal{"a " + name + " project", file, line, "this release prepares npm projects only (package-lock.json); pnpm and Yarn are not supported yet"}
}
