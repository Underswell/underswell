package prep

import (
	"slices"
	"strings"
)

// Recipe is what one preparation runs in its container. Version enters the key (KeyInput.Recipe); Argv, Env and Files
// go into the standard-input bundle (Files are written under /tmp/uw/ first and hold no credential in slice 1); Hosts
// are the deps proxy's allowlist; the cache keeps the paths under /out that start with a Keep prefix and end with no
// Drop suffix.
type Recipe struct {
	Version    string
	Argv, Env  []string
	Files      []BundleFile
	Hosts      []string
	Keep, Drop []string
	Notes      []string // what the recipe's list added, for the preparation's evidence
	// Check names what uw-prep checks after the recipe succeeded, before the cache is laid out: "" or "go" (GoVerifyIn).
	Check string
	// Dirs are the directories under /out that stay present, empty when the recipe fetched nothing, after the cache is laid
	// out: the sandbox mounts each of them (DepMounts) by volume subpath, and a subpath a tool left out makes the mount fail.
	// Each is a clean relative path that the cache keeps (CheckDirs).
	Dirs []string
}

// work is the copy of the inputs a recipe runs in; viaProxy names the deps proxy on the preparation's network.
const (
	work     = "/tmp/uw/work"
	viaProxy = "HTTPS_PROXY=http://proxy:3128"
)

// Keeps reports whether the cache keeps p, a path under /out (slash separated, relative).
func (r Recipe) Keeps(p string) bool {
	in := false
	for _, k := range r.Keep {
		in = in || p == k || strings.HasPrefix(p, k+"/")
	}
	for _, d := range r.Drop {
		in = in && !strings.HasSuffix(p, d)
	}
	return in
}

// KeepsDir reports whether Finish leaves the directory p (relative, slash separated) in place: the cache keeps it (Keeps), or
// a path the cache keeps lies below it (gh, for gh/caches/modules-2).
func (r Recipe) KeepsDir(p string) bool {
	return r.Keeps(p) || slices.ContainsFunc(r.Keep, func(k string) bool { return strings.HasPrefix(k, p+"/") })
}

// Bundle is the recipe's standard-input bundle with the values the redactor hides.
func (r Recipe) Bundle(secrets []string, pairs [][2]string) Bundle {
	return Bundle{Argv: r.Argv, Env: r.Env, Files: r.Files, Secrets: secrets, Pairs: pairs, Check: r.Check, Dirs: r.Dirs}
}
