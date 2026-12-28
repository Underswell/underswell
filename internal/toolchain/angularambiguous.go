package toolchain

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Angular's workspace reader and this one could take some declarations differently, so those are refused and no reader
// is imitated.

// angularAmbiguous says what is ambiguous in a workspace that reads, "" for nothing.
func angularAmbiguous(workspace []byte) string {
	text := jsonc(workspace)
	if key, twice := angularRepeated(text, nil); twice {
		return angularTwice(key)
	}
	projects := jsonObject(jsonObject(text)["projects"])
	for _, name := range slices.Sorted(maps.Keys(projects)) {
		project := jsonObject(projects[name])
		if project["architect"] != nil && project["targets"] != nil {
			return "the project " + strconv.Quote(name) + " has both architect and targets: keep one of them"
		}
	}
	return ""
}

func angularTwice(key string) string {
	return "angular.json holds the key " + strconv.Quote(key) + " twice: keep one of them"
}

// angularRepeated gives the first key, as its path, that stands twice in an object that is read; twice is false for none.
// The path of an empty key can be empty, so only twice says that there is one.
func angularRepeated(raw []byte, at []string) (key string, twice bool) {
	d := json.NewDecoder(bytes.NewReader(raw))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return "", false
	}
	seen := map[string]bool{}
	for d.More() {
		t, err := d.Token()
		key, ok := t.(string)
		var value json.RawMessage
		if err != nil || !ok || d.Decode(&value) != nil {
			return "", false
		}
		here := append(slices.Clone(at), key)
		if seen[key] {
			return strings.Join(here, "."), true
		}
		seen[key] = true
		if angularRead(here) {
			if repeated, found := angularRepeated(value, here); found {
				return repeated, true
			}
		}
	}
	return "", false
}

// angularRead tells whether the object at a path is read: projects, a project, its architect or targets, all of the
// tested target, and the cli settings of the workspace and of a project. angularReplaced reads the build target.
func angularRead(at []string) bool {
	switch len(at) {
	case 1, 2:
		return at[0] == "projects" || at[0] == "cli"
	case 3:
		return at[2] == "architect" || at[2] == "targets" || at[2] == "cli"
	case 4:
		return at[3] == "test" || at[2] == "cli"
	}
	return true
}
