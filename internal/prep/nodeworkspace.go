package prep

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// WorkspaceRefusal says why a pnpm-workspace.yaml is not taken: line, setting and reason.
type WorkspaceRefusal struct {
	Line     int
	Key, Why string
}

func (e *WorkspaceRefusal) Error() string {
	return "prep: pnpm-workspace.yaml line " + strconv.Itoa(e.Line) + ": " + e.Why
}

// pnpm reads settings, registries and plugins from this file too, and Underswell controls those: only the member list
// and the lock file's tables are kept; build-script settings are dropped, no script runs.
var (
	workspaceKept    = []string{"packages", "catalog", "catalogs", "overrides"}
	workspaceDropped = []string{"onlyBuiltDependencies", "ignoredBuiltDependencies", "neverBuiltDependencies"}
	workspaceKey     = regexp.MustCompile("^([A-Za-z][A-Za-z0-9]*):( .*)?$")
)

// PnpmWorkspace is the pnpm-workspace.yaml of a preparation: the project's packages, catalog, catalogs and overrides
// blocks, line for line, under a comment. Any other setting, a line that is no plain top-level key, a document marker, a
// control or non-ASCII character is a *WorkspaceRefusal naming its line.
func PnpmWorkspace(raw string) (string, error) {
	out := []string{"# the project's file, reduced by Underswell to its packages, catalog, catalogs and overrides"}
	keep, key := false, ""
	for i, l := range strings.Split(strings.ReplaceAll(raw, string(rune(13))+nl, nl), nl) {
		t, no := strings.TrimSpace(l), i+1
		for _, c := range []byte(l) {
			if c >= 127 || c < 32 && c != 9 {
				return "", &WorkspaceRefusal{no, "", "a control or non-ASCII character"}
			}
		}
		switch {
		case t == "" || t[0] == '#':
		case l[0] == ' ' || l[0] == 9 || l[0] == '-' && (len(l) == 1 || l[0:2] == "- "):
			if key == "" {
				return "", &WorkspaceRefusal{no, "", "a line before the first setting"}
			}
		default:
			m := workspaceKey.FindStringSubmatch(l)
			if m == nil {
				return "", &WorkspaceRefusal{no, "", "a line that is no plain top-level setting"}
			}
			key = m[1]
			keep = slices.Contains(workspaceKept, key)
			if !keep && !slices.Contains(workspaceDropped, key) {
				return "", &WorkspaceRefusal{no, key, "the setting " + key + " comes from Underswell, not the repository: only packages, catalog, catalogs and overrides are read"}
			}
		}
		if keep {
			out = append(out, l)
		}
	}
	return strings.TrimRight(strings.Join(out, nl), nl) + nl, nil
}
