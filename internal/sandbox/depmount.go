package sandbox

import (
	"errors"
	"fmt"
	"regexp"
)

// DepMount is one read-only volume-subpath mount of a tool container at a fixed path: a tool of the tools volume or a
// cache of a preparation's deps volume. Only the paths and subpaths of depRules exist, so no volume is mounted whole
// and no path of the container is chosen by a task.
type DepMount struct{ Volume, Subpath, Target string }

var (
	toolSub = regexp.MustCompile("^(maven|gradle)/[0-9][0-9A-Za-z._-]*$")
	volName = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.-]*$")
)

// depRules are the fixed targets and the subpath each takes: a tool by its version, a cache by its name. The last three
// are the Node, Rust and Go caches: node_modules at /node_modules, where the approved observers resolve it from /work,
// the vendored crates at /opt/uw/vendor, and the Go module seed at /opt/uw/modseed with its pkg/mod below it, which the
// approved module-seed step copies.
var depRules = map[string]string{"/opt/uw/maven": "maven/", "/opt/uw/gradle": "gradle/", "/opt/uw/m2": "m2", "/opt/uw/gradle-ro": "gh/caches",
	"/opt/uw/nuget-feed": "nuget-feed", "/opt/uw/nuget-pk": "nuget-pk", "/opt/uw/pylib": "pylib",
	"/node_modules": "node_modules", "/opt/uw/vendor": "vendor", "/opt/uw/modseed": "modseed"}

// Check refuses a mount whose target is not fixed, whose subpath is not the one its target takes, whose volume name is
// not plain, or that the mount checker refuses.
func (m DepMount) Check(c MountChecker) error {
	rule, ok := depRules[m.Target]
	tool := m.Target == "/opt/uw/maven" || m.Target == "/opt/uw/gradle"
	switch {
	case !ok:
		return fmt.Errorf("dependency mount target %q is not a fixed path", m.Target)
	case tool && (!toolSub.MatchString(m.Subpath) || m.Subpath[:len(rule)] != rule), !tool && m.Subpath != rule:
		return fmt.Errorf("dependency mount %s takes the subpath %s, not %q", m.Target, rule, m.Subpath)
	case !volName.MatchString(m.Volume):
		return fmt.Errorf("dependency mount volume %q is not a plain name", m.Volume)
	}
	return c.Check(Mount{Source: m.Volume, Target: m.Target, Volume: true, ReadOnly: true, Subpath: m.Subpath})
}

// DepFlags are the docker flags of ms, in order: each mount checked, no target twice.
func DepFlags(ms []DepMount, c MountChecker) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, m := range ms {
		if err := m.Check(c); err != nil {
			return nil, err
		}
		if seen[m.Target] {
			return nil, errors.New("dependency mount " + m.Target + " is listed twice")
		}
		seen[m.Target] = true
		out = append(out, "--mount=type=volume,src="+m.Volume+",dst="+m.Target+",volume-subpath="+m.Subpath+",readonly")
	}
	return out, nil
}
