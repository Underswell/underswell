package tdd

import (
	"regexp"
	"slices"
	"strings"
)

// SwiftFile is one regular file of a candidate archive: its name from the archive root and its bytes.
type SwiftFile struct {
	Name string
	Data []byte
}

var (
	swiftManifest = regexp.MustCompile("[.](package|plugin|macro|binaryTarget)[[:space:]]*[(]|plugins[[:space:]]*:")
	swiftXCTest   = regexp.MustCompile("(^|[^A-Za-z0-9_])XCTest")
	swiftMacro    = regexp.MustCompile("#externalMacro|@freestanding[[:space:]]*[(]|@attached[[:space:]]*[(]")
	swiftParam    = regexp.MustCompile("@Test[[:space:]]*[(]([^()]|[(][^()]*[)])*arguments[[:space:]]*:")
)

// CheckSwiftScope is the scope check of the archive of a Swift task (section 1.2): names that are not clean relative
// paths or are repeated, root names the job reserves, paths that a case-insensitive volume holds as one, no manifest at
// the root or another one beside it, and no source that needs a dependency, a package plugin, a package macro, XCTest
// or a parameterized test. It reads names and bytes by pattern, so it refuses what merely looks like one (a comment): a
// scope check, not a barrier, as Package.swift runs under confinement. Every problem is named, sorted.
func CheckSwiftScope(files []SwiftFile) error {
	var ps problems
	var names []string
	seen, root := map[string]bool{}, false
	for _, f := range files {
		n := f.Name
		for _, c := range strings.Split(n, "/") {
			if c == "" || c == "." || c == ".." {
				ps.add("the name %q is not a clean relative path", n)
				break
			}
		}
		if seen[n] {
			ps.add("the name %q is in the archive twice", n)
		}
		seen[n] = true
		names = append(names, n)
		if r := swiftReserved(n); r != "" {
			ps.add("the name %q starts with the reserved name %s", n, r)
		}
		if strings.HasPrefix(n, "Plugins/") || strings.HasPrefix(n, "Package@") && !strings.Contains(n, "/") {
			ps.add("the name %q is a package plugin or a manifest beside Package.swift", n)
		}
		data := string(f.Data)
		switch {
		case n == "Package.swift":
			root = true
			if swiftManifest.MatchString(data) {
				ps.add("Package.swift declares a dependency, a plugin, a macro or a binary target")
			}
		case strings.HasSuffix(n, ".swift"):
			if swiftXCTest.MatchString(data) {
				ps.add("%s uses XCTest", n)
			}
			if swiftMacro.MatchString(data) {
				ps.add("%s uses or declares a package macro", n)
			}
			if swiftParam.MatchString(data) {
				ps.add("%s has a parameterized test", n)
			}
		}
	}
	if !root {
		ps.add("the archive has no Package.swift at its root")
	}
	if a, b := swiftFold(names); a != "" {
		ps.add("the names %q and %q are one on a case-insensitive volume", a, b)
	}
	slices.Sort(ps)
	return ps.err()
}
