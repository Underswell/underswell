package prep

import (
	"slices"
	"strings"
)

// tables are the tables of a TOML value: a table, an array's tables, or one nil table for anything else.
func tables(v any) []map[string]any {
	if l, ok := v.([]any); ok {
		var out []map[string]any
		for _, x := range l {
			out = append(out, tables(x)...)
		}
		return out
	}
	t, _ := v.(map[string]any)
	return []map[string]any{t}
}

func str(v any) string { s, _ := v.(string); return s }

// firstTable is the first table of tables(v), or nil: an empty array has none.
func firstTable(v any) map[string]any {
	if l := tables(v); len(l) > 0 {
		return l[0]
	}
	return nil
}

// isTable and isList report that a key is absent or has that shape.
func isTable(v any) bool { _, ok := v.(map[string]any); return ok || v == nil }

func isList(v any) bool { _, ok := v.([]any); return ok || v == nil }

// marked reports a marker: anything but an absent key or an empty string, a value of another type included.
func marked(v any) bool { return v != nil && v != "" }

// forked reports resolution-markers: anything but an absent key or an empty array.
func forked(v any) bool {
	l, ok := v.([]any)
	return v != nil && (!ok || len(l) > 0)
}

// orMarkers joins markers by or, sorted and without repeats.
func orMarkers(ms []string) string {
	ms = slices.Compact(slices.Sorted(slices.Values(ms)))
	if len(ms) == 1 {
		return ms[0]
	}
	return "(" + strings.Join(ms, ") or (") + ")"
}

// lockEntry is one package table of a TOML lock: the package, whether it is the project itself, and its edges
// (the name and marker of each dependency). gates names the dependencies it brings under a marker, or in a form not read.
type lockEntry struct {
	lockPkg
	local bool
	deps  [][2]string
	gates []string
}

// lockTable is the package of a table, its sha256s from files, wheels and sdist, and marker.
func lockTable(t map[string]any, marker string) lockEntry {
	e := lockEntry{lockPkg: lockPkg{name: str(t["name"]), version: str(t["version"]), marker: marker, wheels: wheelNames(t)}}
	e.unsure = marked(t["marker"]) || marked(t["markers"]) || forked(t["resolution-markers"])
	for _, f := range slices.Concat(tables(t["files"]), tables(t["wheels"]), tables(t["sdist"])) {
		e.hashes = append(e.hashes, str(f["hash"]))
	}
	return e
}
