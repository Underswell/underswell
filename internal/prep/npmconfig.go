package prep

import (
	"slices"
	"strings"
)

// npmKeys are the only settings of a project's .npmrc a preparation takes, each a boolean that changes how the locked
// set is laid out and nothing about where it comes from (Underswell, not the repository, controls the registries,
// tokens and scripts).
var npmKeys = []string{"engine-strict", "legacy-peer-deps", "strict-peer-deps"}

// NpmConfig is the .npmrc of a preparation: the project's allowed settings, sorted, one per line, and the names of
// the keys it dropped (never their values, which may hold a credential). Comment lines start with # or ;.
func NpmConfig(data string) (rendered string, ignored []string) {
	taken := map[string]string{}
	for _, l := range strings.Split(data, nl) {
		l = strings.TrimSpace(l)
		k, v, ok := strings.Cut(l, "=")
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		switch {
		case l == "" || l[0] == '#' || l[0] == ';':
		case ok && slices.Contains(npmKeys, k) && (v == "true" || v == "false"):
			taken[k] = v
		default:
			ignored = append(ignored, k)
		}
	}
	for _, k := range npmKeys {
		if v, ok := taken[k]; ok {
			rendered += k + "=" + v + nl
		}
	}
	slices.Sort(ignored)
	return rendered, slices.Compact(ignored)
}
