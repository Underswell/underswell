package prep

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// forkedVersions is, of each name pkgs locks in more than one version, those versions, sorted.
func forkedVersions(pkgs []lockPkg) map[string][]string {
	all := map[string][]string{}
	for _, p := range pkgs {
		n := normal(p.name)
		all[n] = append(all[n], p.version)
	}
	for n, vs := range all {
		slices.Sort(vs)
		if all[n] = slices.Compact(vs); len(all[n]) < 2 {
			delete(all, n)
		}
	}
	return all
}

// uvForks keeps, of each package a uv.lock locks in several versions, the one version whose resolution-markers hold
// for the sandbox at python, and names the versions taken. None or two refuse.
func uvForks(s string, pkgs []lockPkg, python string) ([]lockPkg, string, error) {
	forks := forkedVersions(pkgs)
	if len(forks) == 0 {
		return pkgs, "", nil
	}
	doc, err := parseTOML(s)
	if err != nil {
		return nil, "", err
	}
	ts, took, said := tables(doc["package"]), map[string]string{}, []string{}
	for _, n := range slices.Sorted(maps.Keys(forks)) {
		held, err := heldVersions(ts, n, python)
		if err != nil {
			return nil, "", err
		}
		if len(held) != 1 {
			return nil, "", fmt.Errorf("%s is locked in the versions %s: %d of them hold for %s, not exactly one",
				quoted(n), quotedAll(forks[n]), len(held), sandboxAt(python))
		}
		if !versionForm.MatchString(held[0]) {
			return nil, "", fmt.Errorf("%s: the version %s does not have the form of a PEP 440 version", quoted(n), quoted(held[0]))
		}
		took[n], said = held[0], append(said, quoted(n)+" "+quoted(held[0]))
	}
	if err := uvEdges(ts, pkgs, took, python); err != nil {
		return nil, "", err
	}
	pkgs = slices.DeleteFunc(pkgs, func(p lockPkg) bool { v := took[normal(p.name)]; return v != "" && p.version != v })
	return pkgs, "uv.lock locks some packages in several versions; taken for " + sandboxAt(python) + ": " + strings.Join(said, ", "), nil
}

// heldVersions is the versions of name with a resolution-marker that holds. Each registry entry of the name needs
// markers; a local entry is no candidate, as it is none in a lock without a fork.
func heldVersions(ts []map[string]any, name, python string) ([]string, error) {
	var held []string
	for _, t := range ts {
		if normal(str(t["name"])) != name || localSource(firstTable(t["source"])) {
			continue
		}
		ms, _ := t["resolution-markers"].([]any)
		if len(ms) == 0 {
			return nil, errors.New(quoted(name) + " is locked twice, differently, and an entry has no resolution-markers")
		}
		holds := false
		for _, m := range ms {
			ok, err := holdsAtEveryPatch(str(m), python)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", quoted(name), err)
			}
			holds = holds || ok
		}
		if holds {
			held = append(held, str(t["version"]))
		}
	}
	slices.Sort(held)
	return slices.Compact(held), nil
}
