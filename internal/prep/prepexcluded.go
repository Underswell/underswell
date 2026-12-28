package prep

import (
	"errors"
	"slices"
	"strings"
)

// InstalledExcluded names the excluded distributions that a pip installation left in the cache: the NAME-VERSION.dist-info
// directories of pylib, by PEP 503 name, once each. The excluded names are matched by name, not by the lines of the list.
func InstalledExcluded(entries []Entry, excluded []string) []string {
	var out []string
	for _, e := range entries {
		dir, ok := strings.CutPrefix(e.Path, "pylib/")
		stem, ok2 := strings.CutSuffix(strings.SplitN(dir, "/", 2)[0], ".dist-info")
		i := strings.LastIndex(stem, "-")
		if !ok || !ok2 || i < 1 {
			continue
		}
		n := normal(stem[:i])
		if slices.ContainsFunc(excluded, func(x string) bool { return normal(x) == n }) && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// checkExcluded refuses a preparation that installed a package the project's admin excluded, whichever line or dependency
// brought it in: the installation is checked, not only the list.
func (r Run) checkExcluded(es []Entry) error {
	if bad := InstalledExcluded(es, r.Excluded); len(bad) > 0 {
		return errors.New("prep: the installation brought in " + strings.Join(bad, ", ") + ", which the project excludes; " +
			"another requirement needs it or the list spells it in a way the exclusion does not see: exclude what needs it too, or change the list")
	}
	return nil
}
