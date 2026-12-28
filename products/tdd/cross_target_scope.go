package tdd

import (
	"bytes"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
)

// crossTargetList is go list's format for a package that has Go files under the GOOS it runs with.
const crossTargetList = "{{if or .GoFiles .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}"

// crossTargetPackages are the packages GOOS g is type-checked in: the directories whose Go files name g, read as
// crossTargets reads them, kept by go list under g (env) when they have Go files there. Not the whole tree: a package
// that names no other GOOS is held to linux only. A go list that does not run or exits non-zero is an error, so the
// check fails closed.
func crossTargetPackages(sys ObserverSystem, root string, tree []string, g string, env []string, stderr io.Writer) ([]string, error) {
	modules := map[string]bool{}
	for _, f := range tree {
		if path.Base(f) == "go.mod" && path.Dir(f) != "." {
			modules[path.Dir(f)] = true
		}
	}
	var dirs []string
	for _, f := range tree {
		if !strings.HasSuffix(f, ".go") || crossTargetSkipped(f, modules) {
			continue
		}
		src, err := sys.ReadFile(path.Join(root, f))
		if err != nil {
			return nil, err
		}
		if d := "./" + path.Dir(f); slices.Contains(crossTargetNames(f, src), g) && !slices.Contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	if len(dirs) == 0 {
		return nil, nil
	}
	slices.Sort(dirs)
	var out bytes.Buffer
	argv := append(slices.Clone(env), append([]string{"list", "-e", "-f", crossTargetList}, dirs...)...)
	code, err := sys.Run(root, argv, &out, stderr)
	if err == nil && code != 0 {
		err = fmt.Errorf("go list exited with code %d", code)
	}
	if err != nil {
		return nil, err
	}
	return strings.Fields(out.String()), nil
}
