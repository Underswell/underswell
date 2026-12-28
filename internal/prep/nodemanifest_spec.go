package prep

import (
	"regexp"
	"slices"
	"strings"
)

var (
	nodeRange = regexp.MustCompile("^[0-9A-Za-z.*^~<>=|,+_ -]*$")
	nodeName  = regexp.MustCompile("^(@[a-z0-9][a-z0-9._~-]*/)?[a-z0-9][a-z0-9._~-]*$")
	nodeRef   = regexp.MustCompile("^[$](@[a-z0-9][a-z0-9._~-]*/)?[a-z0-9][a-z0-9._~-]*$")
	nodeCat   = regexp.MustCompile("^catalog:[A-Za-z0-9._-]*$")
	nodeFile  = []string{".tgz", ".tar", ".tar.gz", ".zip"}
)

// plainRange reports whether s is a version range or a tag: no path, no URL, no scheme and no archive name.
func plainRange(s string) bool {
	return nodeRange.MatchString(s) && !strings.HasPrefix(s, ".") && !slices.ContainsFunc(nodeFile, func(x string) bool { return strings.HasSuffix(s, x) })
}

// registrySpec reports whether a dependency spec is a registry version: a range or a tag, npm: and a registry package with
// its range, a reference to a direct dependency ($name) or a pnpm catalog entry.
func registrySpec(s string) bool {
	if rest, ok := strings.CutPrefix(s, "npm:"); ok {
		name, rng := rest, ""
		if i := strings.LastIndex(rest, "@"); i > 0 {
			name, rng = rest[:i], rest[i+1:]
		}
		return nodeName.MatchString(name) && plainRange(rng)
	}
	return plainRange(s) || nodeRef.MatchString(s) || nodeCat.MatchString(s)
}
