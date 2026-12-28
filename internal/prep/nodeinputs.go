package prep

import (
	"path"
	"slices"
	"strings"
)

// nodeInputNames are the files a Node preparation reads, wherever they lie (workspaces keep a package.json in each
// member). The project's .npmrc, .yarnrc, .yarnrc.yml, .yarn/ and .pnp files are never inputs: they can name
// registries, plugins and scripts, which Underswell controls; only NpmConfig's settings pass.
var nodeInputNames = []string{"package.json", "package-lock.json", "npm-shrinkwrap.json", "pnpm-lock.yaml", "pnpm-workspace.yaml", "yarn.lock"}

// NodeInputs are the files of paths (the start tree, slash separated) that a Node preparation reads: no source file,
// nothing under node_modules or .git.
func NodeInputs(paths []string) []string {
	var out []string
	for _, p := range paths {
		if slices.Contains(nodeInputNames, path.Base(p)) && !strings.HasPrefix(p, ".git/") && !strings.HasPrefix(p, "node_modules/") &&
			!strings.Contains(p, "/node_modules/") {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
