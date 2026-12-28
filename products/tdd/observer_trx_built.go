package tdd

import (
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// observerReportNames lists the reports of the glob's directory, sorted; the glob's "*" never crosses a "/".
func observerReportNames(a ObserverArgs, sys ObserverSystem) ([]string, error) {
	dir, base := path.Split(a.ReportsGlob)
	listed, err := sys.Files(path.Clean(dir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil // no test step has made the directory: no other answer is absence
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range listed {
		if ok, _ := path.Match(base, f); ok {
			out = append(out, dir+f)
		}
	}
	slices.Sort(out)
	return out, nil
}

// observerDllsBefore holds the bytes of every dll of the tree before any step, for a run that reads TRX reports.
func observerDllsBefore(a ObserverArgs, sys ObserverSystem, root string) (map[string]string, error) {
	before := map[string]string{}
	if a.Format != "trx" || a.ReportsGlob == "" {
		return before, nil
	}
	tree, err := sys.Files(root)
	if err != nil {
		return nil, err
	}
	for _, f := range tree {
		if !strings.HasSuffix(f, ".dll") {
			continue
		}
		p := path.Join(root, f)
		regular, err := sys.Regular(p)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if regular {
			raw, err := sys.ReadFile(p)
			if err != nil {
				return nil, err
			}
			before[f] = string(raw)
		}
	}
	return before, nil
}
