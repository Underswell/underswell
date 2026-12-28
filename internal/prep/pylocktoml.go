package prep

import "errors"

// tomlLock reads the packages of a uv.lock, poetry.lock or pdm.lock with their sha256s (files, wheels, sdist) and
// markers. A package's marker is the one its lock records (pdm's marker, poetry's markers); else, when every edge to
// it has a marker, those joined by or; else none. A parent's marker is not carried to its children (a recorded limit:
// such a child is installed; if it has no wheel, the no-wheel diagnostic names it). The project itself is skipped.
func tomlLock(kind, s string) ([]lockPkg, error) {
	doc, err := parseTOML(s)
	if err != nil {
		return nil, err
	}
	read := map[string]func(map[string]any) (lockEntry, error){"uv.lock": uvEntry, "poetry.lock": poetryEntry, "pdm.lock": pdmEntry}[kind]
	var es []lockEntry
	edges, always, gated := map[string][]string{}, map[string]bool{}, map[string]bool{}
	for _, t := range tables(doc["package"]) {
		if t == nil {
			continue
		}
		e, err := read(t)
		if err != nil {
			return nil, errors.New(e.name + " " + err.Error())
		}
		for _, d := range e.deps {
			n := normal(d[0])
			always[n] = always[n] || d[1] == ""
			edges[n] = append(edges[n], d[1])
		}
		for _, d := range e.gates {
			gated[normal(d)] = true
		}
		es = append(es, e)
	}
	var out []lockPkg
	for _, e := range es {
		if n := normal(e.name); e.marker == "" && !always[n] && len(edges[n]) > 0 {
			e.marker = orMarkers(edges[n])
		}
		e.unsure = e.unsure || gated[normal(e.name)]
		if !e.local {
			out = append(out, e.lockPkg)
		}
	}
	return out, nil
}
