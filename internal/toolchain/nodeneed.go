package toolchain

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
)

var (
	nodeVersion = regexp.MustCompile("^v?([0-9]+(?:[.](?:[0-9]+|x)){0,2})$")
	pmForm      = regexp.MustCompile("^(npm|pnpm|yarn)@([0-9]+[.][0-9]+[.][0-9]+)(?:[+](sha(?:1|224|256|384|512)[.][0-9a-f]+))?$")
)

// nodePackage is the part of package.json the toolchain reads.
type nodePackage struct {
	Engines        struct{ Node string }
	Volta          struct{ Node string }
	PackageManager string
}

// ReadNode gives the Node versions a project file declares: .nvmrc and .node-version (the exact version, no alias such
// as lts/*), and package.json's volta.node (exact), engines.node (a range) and packageManager. What is node,
// node-range or package-manager. A form it cannot read gives a *Refusal, never a guess.
func ReadNode(file string, data []byte) ([]Declared, error) {
	var out []Declared
	add := func(what, v string) {
		out = append(out, Declared{"node", what, v, file, lineAt(data, max(bytes.Index(data, []byte(v)), 0))})
	}
	switch {
	case strings.HasSuffix(file, ".nvmrc") || strings.HasSuffix(file, ".node-version"):
		for i, l := range strings.Split(string(data), nl) {
			if v := strings.TrimSpace(l); v != "" && !strings.HasPrefix(v, "#") {
				if !nodeVersion.MatchString(v) {
					return nil, &Refusal{"the Node version " + v, file, i + 1, "it is not a version number such as 22 or 22.11.0: write the version, not an alias"}
				}
				return []Declared{{"node", "node", strings.TrimPrefix(v, "v"), file, i + 1}}, nil
			}
		}
	case strings.HasSuffix(file, "package.json"):
		var p nodePackage
		if err := json.Unmarshal(data, &p); err != nil {
			return nil, &Refusal{"package.json", file, 1, "it is not valid JSON: " + err.Error()}
		}
		for _, d := range [][2]string{{"node", p.Volta.Node}, {"node-range", p.Engines.Node}, {"package-manager", p.PackageManager}} {
			if d[1] != "" {
				add(d[0], d[1])
			}
		}
	}
	return out, nil
}

// PackageManager is a corepack package manager: its name, its version and the +sha digest that pins its archive.
type PackageManager struct{ Name, Version, Sum string }

// ParsePackageManager reads package.json's packageManager value, name@X.Y.Z with an optional +shaN.hex digest.
func ParsePackageManager(d Declared) (PackageManager, error) {
	m := pmForm.FindStringSubmatch(d.Value)
	if m == nil {
		return PackageManager{}, &Refusal{"the package manager " + d.Value, d.File, d.Line, "it is not npm, pnpm or yarn at an exact version such as pnpm@9.15.0"}
	}
	return PackageManager{m[1], m[2], m[3]}, nil
}
