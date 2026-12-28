package toolchain

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// angularMajor is the oldest @angular/build whose unit builder takes this run.
const angularMajor = 21

// angularVersions holds "ng test" to the installed packages.
func angularVersions(refuse func(string) (bool, error), installed func(string) string) (bool, error) {
	version := installed("@angular/build")
	first, _, _ := strings.Cut(version, ".")
	major, err := strconv.Atoi(first)
	switch {
	case err != nil:
		return refuse("no version of @angular/build is read: the project needs it at 21 or later")
	case major < angularMajor:
		return refuse("ng test needs @angular/build 21 or later; the project has " + strconv.Quote(version))
	case installed("@angular/cli") == "":
		return refuse("ng test needs @angular/cli: add it to devDependencies")
	}
	return true, nil
}

// angularTargets gives the targets of a workspace that run it and the names of their projects, in the order of the names.
func angularTargets(workspace []byte) (targets []map[string]json.RawMessage, names []string, ok bool) {
	var top map[string]json.RawMessage
	if json.Unmarshal(jsonc(workspace), &top) != nil || top == nil {
		return nil, nil, false
	}
	if _, present := top["projects"]; !present {
		return nil, nil, true
	}
	projects := jsonObject(top["projects"])
	for _, name := range slices.Sorted(maps.Keys(projects)) {
		for _, key := range []string{"architect", "targets"} {
			if raw, found := jsonObject(jsonObject(projects[name])[key])["test"]; found {
				targets, names = append(targets, jsonObject(raw)), append(names, name)
			}
		}
	}
	return targets, names, true
}
