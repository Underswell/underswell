package toolchain

import (
	"path"
	"slices"
	"strings"
)

// nodeNoCandidate are folders whose projects are never the Node root, at any depth: installed packages and sample data.
var nodeNoCandidate = []string{"node_modules", "fixtures", "examples", "testdata"}

// nodeListed reports whether the engine's tree list can hold p. It drops a path over 512 bytes or with a control character;
// a component with a leading dash is left out too. NodeRoot and AngularConfigs skip such a path themselves, so that the
// engine and the observer, which lists every file, see the same candidates.
func nodeListed(p string) bool {
	return len(p) <= 512 && !strings.HasPrefix(p, "-") && !strings.Contains(p, "/-") &&
		!strings.ContainsFunc(p, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

// nodeExcluded reports whether the file p is never part of a candidate: not listed, or under a folder that never is one.
func nodeExcluded(p string) bool {
	return !nodeListed(p) || slices.ContainsFunc(strings.Split(path.Dir(p), "/"), func(d string) bool { return slices.Contains(nodeNoCandidate, d) })
}

// NodeRoot gives the Node root of a commit from its file list, repository relative with "/", "" for the repository
// root. It is the one rule of the engine and of the observer: the root when it holds package.json and a lock file;
// otherwise the one folder that holds both; with several, web when it is one of them, else a *Refusal that names them.
// found is false when no folder holds both: root is then web when only web has a package.json and "" otherwise, so that
// the lock file refusal names the folder it always named.
func NodeRoot(files []string) (root string, found bool, err error) {
	present := map[string]bool{}
	for _, f := range files {
		if nodeListed(f) {
			present[f] = true
		}
	}
	var dirs []string
	for _, f := range files {
		if path.Base(f) != "package.json" || nodeExcluded(f) {
			continue
		}
		d := path.Dir(f)
		if slices.ContainsFunc(nodeLocks, func(l [2]string) bool { return present[path.Join(d, l[0])] }) {
			dirs = append(dirs, d)
		}
	}
	slices.Sort(dirs)
	dirs = slices.Compact(dirs) // a path listed twice is one file
	switch {
	case slices.Contains(dirs, "."):
		return "", true, nil
	case len(dirs) == 1:
		return dirs[0], true, nil
	case slices.Contains(dirs, "web"):
		return "web", true, nil
	case len(dirs) > 1:
		return "", false, &Refusal{"one Node project folder", path.Join(dirs[0], "package.json"), 0,
			"several folders hold package.json and a lock file: " + strings.Join(dirs, "/, ") + "/; keep one of them, or name the one to use web/"}
	case !present["package.json"] && present["web/package.json"]:
		return "web", false, nil
	}
	return "", false, nil
}
