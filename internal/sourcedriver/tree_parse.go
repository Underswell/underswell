package sourcedriver

import (
	"errors"
	"strings"
)

// ParseTreeArgs accepts --tree=list or --tree=read first, then --base=<commit> once, and for read one to MaxTreePaths
// distinct --path=<p>; list takes no path. It refuses every other argument.
func ParseTreeArgs(args []string) (TreeArgs, error) {
	bad := errors.New("uw-target-read tree mode: --tree=list|read, --base=<commit> and for read --path=<p> (1 to 64, distinct)")
	if !IsTreeMode(args) {
		return TreeArgs{}, bad
	}
	a := TreeArgs{Mode: strings.TrimPrefix(args[0], treeFlag)}
	for _, arg := range args[1:] {
		switch {
		case strings.HasPrefix(arg, baseFlag) && a.Base == "":
			a.Base = strings.TrimPrefix(arg, baseFlag)
		case strings.HasPrefix(arg, pathFlag) && a.Mode == TreeModeRead:
			a.Paths = append(a.Paths, strings.TrimPrefix(arg, pathFlag))
		default:
			return TreeArgs{}, bad
		}
	}
	seen := map[string]bool{}
	for _, p := range a.Paths {
		if !ValidTreePath(p) || seen[p] {
			return TreeArgs{}, bad
		}
		seen[p] = true
	}
	switch {
	case !commitPattern.MatchString(a.Base), a.Mode != TreeModeList && a.Mode != TreeModeRead,
		a.Mode == TreeModeList && len(a.Paths) != 0, a.Mode == TreeModeRead && (len(a.Paths) == 0 || len(a.Paths) > MaxTreePaths):
		return TreeArgs{}, bad
	}
	return a, nil
}
