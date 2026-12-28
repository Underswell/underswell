package toolchain

import (
	"encoding/json"
	"path"
	"slices"
	"strconv"
	"strings"
)

// jsonObject gives the members of a JSON object by their exact names, an empty map for anything else.
func jsonObject(raw json.RawMessage) map[string]json.RawMessage {
	var out map[string]json.RawMessage
	if json.Unmarshal(raw, &out) != nil || out == nil {
		return map[string]json.RawMessage{}
	}
	return out
}

// jsonText gives a JSON string, "" for anything else.
func jsonText(raw json.RawMessage) string {
	var out string
	if json.Unmarshal(raw, &out) != nil {
		return ""
	}
	return out
}

// AngularVitestConfig reports whether the folder root of files holds a configuration that the installed Vitest, of
// version, reads: a workspace file counts below major 4 only, and with no version read it does not.
func AngularVitestConfig(files []string, root, version string) bool {
	names := ViteConfigNames()
	first, _, _ := strings.Cut(version, ".")
	if major, err := strconv.Atoi(first); err == nil && major < 4 {
		names = append(names, VitestWorkspaceNames()...)
	}
	return slices.ContainsFunc(files, func(f string) bool {
		return slices.ContainsFunc(names, func(n string) bool { return f == path.Join(root, n) })
	})
}

// AngularManifestFiles gives the package.json files of files from the folder root up to the top of the tree.
func AngularManifestFiles(files []string, root string) []string {
	var out []string
	for dir := path.Join(".", root); ; dir = path.Dir(dir) {
		if file := path.Join(dir, "package.json"); slices.Contains(files, file) {
			out = append(out, file)
		}
		if dir == "." {
			return out
		}
	}
}

// AngularPackageVersion reads the version of an installed package's package.json, "" when it names none.
func AngularPackageVersion(manifest []byte) string {
	return jsonText(jsonObject(manifest)["version"])
}

// AngularLocked gives the versions an npm lock file locks at the root of node_modules.
func AngularLocked(lock []byte) func(name string) string {
	packages := jsonObject(jsonObject(lock)["packages"])
	return func(name string) string { return AngularPackageVersion(packages["node_modules/"+name]) }
}
