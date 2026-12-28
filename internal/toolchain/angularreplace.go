package toolchain

import (
	"encoding/json"
	"path"
	"strconv"
	"strings"
)

// Angular's unit-test builder applies file replacements: a replaced spec file would report another file.

// angularReplaced says why a build target whose list in force replaces a spec file is refused, "" for none.
func angularReplaced(workspace []byte, project string, options map[string]json.RawMessage) string {
	specifier := "::development"
	if raw := options["buildTarget"]; raw != nil {
		specifier = jsonText(raw)
	}
	parts := strings.Split(specifier, ":")
	if len(parts) < 2 {
		return "" // ng refuses the target string itself
	}
	parts = append(parts, "")[:3]
	if parts[0] == "" {
		parts[0] = project
	}
	if parts[1] == "" {
		parts[1] = "build"
	}
	declared := jsonObject(jsonObject(jsonc(workspace))["projects"])[parts[0]]
	for _, collection := range []string{"architect", "targets"} {
		raw := jsonObject(jsonObject(declared)[collection])[parts[1]]
		if key, twice := angularRepeated(raw, []string{"projects", parts[0], collection, parts[1]}); twice {
			return angularTwice(key)
		}
		target := jsonObject(raw)
		chosen := parts[2]
		if chosen == "" {
			chosen = jsonText(target["defaultConfiguration"])
		}
		sets := []map[string]json.RawMessage{jsonObject(target["options"])}
		for _, name := range strings.Split(chosen, ",") {
			sets = append(sets, jsonObject(jsonObject(target["configurations"])[strings.TrimFunc(name, angularSpace)]))
		}
		var list json.RawMessage
		for _, set := range sets {
			if later, ok := set["fileReplacements"]; ok {
				list = later // a later list replaces an earlier one whole
			}
		}
		if file := angularReplacedSpec(list); file != "" {
			return "the build target " + strconv.Quote(parts[0]+":"+parts[1]) + " replaces the spec file " + strconv.Quote(file) +
				" (fileReplacements), so the run would not run the committed file: remove that replacement"
		}
	}
	return ""
}

// angularReplacedSpec gives the first spec file that a list of replacements replaces, "" for none.
func angularReplacedSpec(raw json.RawMessage) string {
	var list []map[string]json.RawMessage
	_ = json.Unmarshal(raw, &list) // another form is refused by ng itself
	for _, entry := range list {
		file := jsonText(entry["replace"])
		if base := path.Base(path.Clean(file)); strings.Contains(base, ".spec.") || strings.Contains(base, ".test.") {
			return file
		}
	}
	return ""
}
