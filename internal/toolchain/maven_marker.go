package toolchain

import (
	"path"
	"strings"
)

// MavenMarker gives the marker path that p is or lies under, "" when there is none. A marker switches a Maven profile
// on by being there, as a file or as a directory: profile.module-name at a module's root and profile.* in a module's
// src/site/resources. A module's root is a folder with a pom.xml, which has tells. The preparation and the control
// gate of the Maven profiles both go by this rule.
func MavenMarker(p string, has func(string) bool) string {
	for ; p != "."; p = path.Dir(p) {
		name, dir := path.Base(p), path.Dir(p)
		module, site := strings.CutSuffix("/"+dir, "/src/site/resources")
		if name == "profile.module-name" && has(path.Join(dir, "pom.xml")) ||
			site && strings.HasPrefix(name, "profile.") && has(path.Join(strings.TrimPrefix(module, "/"), "pom.xml")) {
			return p
		}
	}
	return ""
}
