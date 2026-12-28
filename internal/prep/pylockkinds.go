package prep

import (
	"errors"
	"slices"
	"strings"
)

var notIndex = errors.New("is not from a package index")

// uvEntry: the project is editable or virtual; another source than a registry is refused; edges from all groups.
func uvEntry(t map[string]any) (lockEntry, error) {
	e, src := lockTable(t, ""), firstTable(t["source"])
	e.unsure = e.unsure || !isTable(t["source"]) || !isTable(t["optional-dependencies"]) || !isTable(t["dev-dependencies"]) || !isList(t["dependencies"])
	if e.local = localSource(src); !e.local && src["registry"] == nil {
		return e, notIndex
	}
	for _, d := range uvDeps(t) {
		e.deps = append(e.deps, [2]string{str(d["name"]), str(d["marker"])})
		if marked(d["marker"]) {
			e.gates = append(e.gates, str(d["name"]))
		}
	}
	return e, nil
}

// uvDeps is the edge tables of a uv.lock package, of its dependencies and of every group.
func uvDeps(t map[string]any) []map[string]any {
	deps := tables(t["dependencies"])
	for _, g := range []string{"optional-dependencies", "dev-dependencies"} {
		for _, l := range firstTable(t[g]) {
			deps = append(deps, tables(l)...)
		}
	}
	return deps
}

// localSource says whether the source of a uv.lock package is the project's own tree, which is never installed.
func localSource(src map[string]any) bool { return src["editable"] != nil || src["virtual"] != nil }

// poetryEntry: markers is a string or a table per group; a package source (git, a path, a URL, another index) is
// refused.
func poetryEntry(t map[string]any) (lockEntry, error) {
	e, ms := lockTable(t, str(t["markers"])), []string{}
	e.unsure = e.unsure || !isTable(t["dependencies"])
	for _, m := range firstTable(t["markers"]) {
		ms = append(ms, str(m))
	}
	if len(ms) > 0 {
		e.marker = orMarkers(ms)
	}
	if t["source"] != nil {
		return e, notIndex
	}
	for n, v := range firstTable(t["dependencies"]) {
		cs := tables(v)
		for _, c := range cs {
			e.deps = append(e.deps, [2]string{n, str(c["markers"])})
		}
		unread := func(c map[string]any) bool { return c == nil || marked(c["markers"]) }
		if _, plain := v.(string); !plain && (len(cs) == 0 || slices.ContainsFunc(cs, unread)) {
			e.gates = append(e.gates, n)
		}
	}
	return e, nil
}

// pdmEntry: the project is editable; git, path and url packages are refused; edges are PEP 508 strings.
func pdmEntry(t map[string]any) (lockEntry, error) {
	e := lockTable(t, str(t["marker"]))
	if e.local = t["editable"] == true; !e.local && (t["git"] != nil || t["path"] != nil || t["url"] != nil) {
		return e, notIndex
	}
	e.unsure = e.unsure || !isList(t["dependencies"])
	l, _ := t["dependencies"].([]any)
	for _, d := range l {
		r, m, _ := strings.Cut(str(d), ";")
		n := reqName.FindString(strings.TrimSpace(r))
		e.deps = append(e.deps, [2]string{n, strings.TrimSpace(m)})
		if strings.TrimSpace(m) != "" {
			e.gates = append(e.gates, n)
		}
	}
	return e, nil
}
