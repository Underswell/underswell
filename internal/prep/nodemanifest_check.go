package prep

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"

	"underswell/internal/toolchain"
)

// SourceRefusal is a dependency of a package.json whose spec is no registry version (a git, file, link, workspace or URL
// source, a path, an alias of one): the install takes registry packages only.
type SourceRefusal struct {
	Line int
	Name string
	Spec string
}

func (r *SourceRefusal) Error() string {
	return "the dependency " + r.Name + " has the spec " + toolchain.PlainSpec(r.Spec, r.Name) + ", which is no registry version"
}

// lineOf is the line of offset at in raw.
func lineOf(raw []byte, at int) int { return 1 + bytes.Count(raw[:at], []byte{10}) }

// checkTable walks a table of specs (overrides nest one level per package) and gives the first that is no registry
// version. t is the table as the file has it; a null table is empty, as it always was.
func checkTable(raw []byte, path string, t member, nested bool) *SourceRefusal {
	if string(bytes.TrimSpace(t.val)) == "null" {
		return nil
	}
	m, ok := members(raw, t.val, t.start)
	if !ok {
		return &SourceRefusal{t.line, path, string(bytes.TrimSpace(t.val))}
	}
	for _, k := range slices.Sorted(maps.Keys(m)) {
		var spec string
		e, v := m[k], bytes.TrimSpace(m[k].val)
		switch {
		case json.Unmarshal(v, &spec) == nil && registrySpec(spec):
		case nested && len(v) > 0 && v[0] == '{':
			if r := checkTable(raw, path+" > "+k, e, true); r != nil {
				return r
			}
		default:
			return &SourceRefusal{e.line, path + " > " + k, string(v)}
		}
	}
	return nil
}

// checkManifest gives the first spec of those tables, or of the overrides of the pnpm key, that is no registry version.
func checkManifest(raw []byte) *SourceRefusal {
	top, ok := members(raw, raw, 0)
	if !ok {
		return nil
	}
	for _, t := range slices.Sorted(maps.Keys(nodeSpecTables)) {
		if e, ok := top[t]; ok {
			if r := checkTable(raw, t, e, nodeSpecTables[t]); r != nil {
				return r
			}
		}
	}
	if p, ok := members(raw, top["pnpm"].val, top["pnpm"].start); ok {
		if o, ok := p["overrides"]; ok {
			return checkTable(raw, "pnpm.overrides", o, true)
		}
	}
	return nil
}

// nodeSpecTables are the tables of a package.json of specs; true where a value may nest.
var nodeSpecTables = map[string]bool{"dependencies": false, "devDependencies": false, "optionalDependencies": false,
	"peerDependencies": false, "overrides": true, "resolutions": true}
