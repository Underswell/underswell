package prep

import (
	"errors"
	"fmt"
	"strconv"

	"underswell/internal/hostarch"
)

// patches bounds the patch levels of a Python minor a marker is evaluated at.
const patches = 100

// sandboxAt names the environment a fork is chosen for.
func sandboxAt(python string) string { return sandboxOn(hostarch.Here, python) }

func sandboxOn(arch hostarch.Arch, python string) string {
	return "Python " + python + " on linux " + arch.Machine
}

// holdsAtEveryPatch evaluates a marker of a uv.lock at python. The image's patch is not known: a marker whose answer
// depends on it is refused.
func holdsAtEveryPatch(marker, python string) (bool, error) {
	first, err := markerHolds(marker, python+".0")
	for z := 1; err == nil && z < patches; z++ {
		var ok bool
		if ok, err = markerHolds(marker, python+"."+strconv.Itoa(z)); err == nil && ok != first {
			err = errors.New("its answer depends on the patch of Python " + python + ", which is not known")
		}
	}
	if err != nil {
		err = fmt.Errorf("the marker %s: %w", quoted(marker), err)
	}
	return first, err
}

// uvEdges refuses an edge that holds for the sandbox and names another version than the one taken.
func uvEdges(ts []map[string]any, pkgs []lockPkg, took map[string]string, python string) error {
	for _, t := range ts {
		if !edgesRead(t, pkgs, took, python) {
			continue
		}
		for _, d := range uvDeps(t) {
			n := normal(str(d["name"]))
			if took[n] == "" || d["version"] == nil {
				continue
			}
			v, isText := d["version"].(string)
			if !isText {
				return fmt.Errorf("%s: an edge of %s names a version that is not a string", quoted(n), quoted(str(t["name"])))
			}
			if v == "" || v == took[n] {
				continue
			}
			if marked(d["marker"]) {
				ok, err := holdsAtEveryPatch(str(d["marker"]), python)
				if err != nil {
					return fmt.Errorf("%s: %w", quoted(n), err)
				}
				if !ok {
					continue
				}
			}
			return fmt.Errorf("%s: an edge of %s names version %s, but the resolution-markers take %s for %s",
				quoted(n), quoted(str(t["name"])), quoted(v), quoted(took[n]), sandboxAt(python))
		}
	}
	return nil
}

// edgesRead says whether the edges of a package table count: the project's, those of a taken entry of a forked
// name, those of a local entry, and those of another package unless its requirement marker rules it out of the sandbox.
func edgesRead(t map[string]any, pkgs []lockPkg, took map[string]string, python string) bool {
	if localSource(firstTable(t["source"])) {
		return true
	}
	name := normal(str(t["name"]))
	if v := took[name]; v != "" {
		return str(t["version"]) == v
	}
	for _, p := range pkgs {
		if normal(p.name) == name && p.marker != "" {
			ok, err := holdsAtEveryPatch(p.marker, python)
			return ok || err != nil
		}
	}
	return true
}
