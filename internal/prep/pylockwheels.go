package prep

import (
	"path"
	"regexp"

	"underswell/internal/toolchain"
)

// lockedVersion is the form of a locked version.
var lockedVersion = regexp.MustCompile("^[0-9A-Za-z.+!_-]+$")

// LockedWheels is the packages of a uv.lock, poetry.lock or pdm.lock that are locked in one version, surely without a
// marker, and list wheels. Another file, or one that is not read, has none.
func LockedWheels(file string, data []byte) []toolchain.Locked {
	kind := path.Base(file)
	if kind != "uv.lock" && kind != "poetry.lock" && kind != "pdm.lock" {
		return nil
	}
	pkgs, err := tomlLock(kind, string(data))
	if err != nil {
		return nil
	}
	entries := map[string]int{}
	for _, p := range pkgs {
		entries[normal(p.name)]++
	}
	var out []toolchain.Locked
	for _, p := range pkgs {
		if entries[normal(p.name)] == 1 && !p.unsure && p.name != "" && len(p.wheels) > 0 &&
			reqName.FindString(p.name) == p.name && lockedVersion.MatchString(p.version) {
			out = append(out, toolchain.Locked{Name: p.name, Version: p.version, Wheels: p.wheels})
		}
	}
	return out
}
