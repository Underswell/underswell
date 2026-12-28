package toolchain

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
)

// npmPackage is the part of a package-lock.json or npm-shrinkwrap.json entry the check reads.
type npmPackage struct {
	Resolved, Integrity     string
	Link, InBundle, Bundled bool
	Dependencies            json.RawMessage
}

// npmParent reports whether the entry k of a packages table lies inside another entry of it, never the root: the directory
// node_modules/a holds the bundled node_modules/a/node_modules/b, and a bundled entry has no other place to come from. The
// parent is checked on its own turn, so a parent that is empty, a link or no registry package refuses the lock there.
func npmParent(m map[string]*npmPackage, k string) bool {
	i := strings.LastIndex(k, "node_modules/")
	if i < 2 {
		return false
	}
	_, ok := m[strings.TrimSuffix(k[:i], "/")]
	return ok
}

// npmLock checks package-lock.json and npm-shrinkwrap.json: lockfileVersion 2 and 3 list every package under packages,
// version 1 nests them under dependencies, and the table the version reads must be there. Each entry but the root is a
// registry tarball with an integrity hash, a bundled one only inside a package of the lock (its source and hash, if it has
// them, are held too); an empty entry, a link, a package that npm did not resolve and a source outside
// the registries are refused with the line of its key or URL, taken from the position of that key in the file (jsonKeyLines).
// The dependencies of an entry are a table of names to ranges in version 2 and 3, and nested entries in version 1, where
// a table that is no map of packages is refused.
func npmLock(c *lockCheck, data []byte) {
	var l struct {
		LockfileVersion        int
		Packages, Dependencies map[string]*npmPackage
	}
	lines := jsonKeyLines(data)
	if err := json.Unmarshal(data, &l); err != nil {
		var syn *json.SyntaxError
		var typ *json.UnmarshalTypeError
		line := 1
		if errors.As(err, &syn) {
			line = lineAt(data, int(min(syn.Offset, int64(len(data)))))
		} else if errors.As(err, &typ) {
			line = lineAt(data, int(min(typ.Offset, int64(len(data)))))
			if strings.EqualFold(typ.Field, "lockfileVersion") && lines[keyPath("lockfileVersion")] > 0 {
				line = lines[keyPath("lockfileVersion")]
			}
		}
		c.fail(line, "the lock file", "it is not an npm lock this install reads: "+err.Error())
		return
	}
	if l.LockfileVersion < 1 || l.LockfileVersion > 3 {
		c.fail(max(lines[keyPath("lockfileVersion")], 1), "the lock file", "its lockfileVersion is not 1, 2 or 3: regenerate it with npm")
	}
	table, top := l.Packages, "packages"
	if l.LockfileVersion <= 1 {
		table, top = l.Dependencies, "dependencies"
	}
	if table == nil && l.LockfileVersion >= 1 && l.LockfileVersion <= 3 {
		c.fail(1, "the lock file", "it has no "+top+" table: regenerate it with npm")
	}
	var walk func(prefix string, path []string, m map[string]*npmPackage)
	walk = func(prefix string, path []string, m map[string]*npmPackage) {
		for _, k := range slices.Sorted(maps.Keys(m)) {
			e, what, here := m[k], "the package "+prefix+k, append(slices.Clone(path), k)
			at := func(more ...string) int { return lines[keyPath(append(slices.Clone(here), more...)...)] }
			switch {
			case e == nil:
				c.fail(at(), what, "it is empty: regenerate the lock file with npm")
				continue
			case k == "":
			case e.Link:
				c.fail(at(), what, "it is a link to a local package: the install takes registry packages only")
			case e.InBundle || e.Bundled:
				if l.LockfileVersion <= 1 && prefix == "" || l.LockfileVersion > 1 && !npmParent(m, k) {
					c.fail(at(), what, "it is bundled outside a package of the lock: the install takes registry packages only")
				}
				if e.Resolved != "" {
					c.url(at("resolved"), e.Resolved)
				}
				if e.Integrity != "" {
					c.integrity(at(), what, e.Integrity)
				}
			case e.Resolved == "":
				c.fail(at(), what, "it has no resolved URL: regenerate the lock file with npm")
			default:
				c.url(at("resolved"), e.Resolved)
				c.integrity(at(), what, e.Integrity)
			}
			if l.LockfileVersion != 1 || len(e.Dependencies) == 0 {
				continue
			}
			var nested map[string]*npmPackage
			if err := json.Unmarshal(e.Dependencies, &nested); err != nil {
				c.fail(at("dependencies"), what, "its dependencies are no table of packages: "+err.Error())
				continue
			}
			if nested == nil {
				c.fail(at("dependencies"), what, "its dependencies are no table of packages")
				continue
			}
			walk(prefix+k+" > ", append(here, "dependencies"), nested)
		}
	}
	walk("", []string{top}, table)
}
