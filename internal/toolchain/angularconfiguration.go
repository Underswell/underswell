package toolchain

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"unicode"
)

// angularKarma is the reason for a project that needs a browser.
const angularKarma = "Angular tests run on Karma, which needs a browser that the sandbox does not have. Move them to Vitest " +
	"with ng generate @schematics/angular:refactor-jasmine-vitest, then try again."

// angularNamedCLI gives the first package file that takes the CLI's name, "" for none: Node resolves @angular/cli from
// the working folder to such a package itself.
func angularNamedCLI(manifests map[string][]byte) string {
	for _, name := range slices.Sorted(maps.Keys(manifests)) {
		if jsonText(jsonObject(jsonc(manifests[name]))["name"]) == "@angular/cli" {
			return name
		}
	}
	return ""
}

// angularSpace tells what JavaScript's trim takes off.
func angularSpace(r rune) bool { return unicode.IsSpace(r) && r != 0x85 || r == 0xfeff }

// angularConfiguration gives the options of the default configuration of a tested target, none when it names none. ok is
// false unless the name is exactly one configuration that exists.
func angularConfiguration(target map[string]json.RawMessage) (options map[string]json.RawMessage, ok bool) {
	raw, set := target["defaultConfiguration"]
	if !set {
		return nil, true
	}
	name := jsonText(raw)
	chosen, found := jsonObject(target["configurations"])[name]
	if !found || name == "" || name != strings.TrimFunc(name, angularSpace) || strings.Contains(name, ",") {
		return nil, false
	}
	return jsonObject(chosen), true
}
