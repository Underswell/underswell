package prep

import (
	"bytes"
	"encoding/json"
	"errors"
)

// nodeManifestKeys are the keys of a package.json the install reads: the name and version, the package manager pin and the
// dependency tables with the rules that resolve them. Nothing else of the project's file reaches the preparation: no
// script, no registry (publishConfig), no setting of a package manager (config, engines, workspaces) and no build setting
// (the pnpm key but its overrides), which the repository must not choose.
var nodeManifestKeys = []string{"name", "version", "packageManager", "dependencies", "devDependencies", "optionalDependencies",
	"peerDependencies", "peerDependenciesMeta", "bundleDependencies", "bundledDependencies", "overrides", "resolutions"}

// NodeManifest is a package.json of a preparation: the keys of nodeManifestKeys of the project's file and the overrides
// of its pnpm key, each value as it is. The install runs no script, and no script, registry or build setting of the
// project reaches the preparation container (the Astra reviews of pkg-dyn-nodewire). A file that is no JSON object is
// an error, and so is a dependency, override or resolution whose spec is no registry version (a *SourceRefusal: a git,
// file, link, workspace or URL source, a path, an alias of anything but a registry package).
func NodeManifest(raw []byte) ([]byte, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errors.New("manifest must be an object")
	}
	var p map[string]json.RawMessage
	_ = json.Unmarshal(m["pnpm"], &p)
	if r := checkManifest(raw); r != nil {
		return nil, r
	}
	kept := map[string]any{}
	for _, k := range nodeManifestKeys {
		if v, ok := m[k]; ok {
			kept[k] = v
		}
	}
	if o, ok := p["overrides"]; ok {
		kept["pnpm"] = map[string]json.RawMessage{"overrides": o}
	}
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	err := e.Encode(kept)
	return b.Bytes(), err
}
