package prep

import (
	"regexp"
	"slices"

	"underswell/internal/hostarch"
)

// noWheel is pip's line for a requirement no wheel satisfies under --only-binary=:all:.
var noWheel = regexp.MustCompile("No matching distribution found for ([^ " + nl + "]+)")

// NoWheel is the per-package diagnostic of a pip preparation that found no wheel, one line per requirement pip names
// in its output; none when it names none.
func NoWheel(output, python string) []string {
	return noWheelOn(hostarch.Here, output, python)
}

// noWheelOn is that for a sandbox of arch.
func noWheelOn(arch hostarch.Arch, output, python string) []string {
	var out []string
	for _, m := range noWheel.FindAllStringSubmatch(output, -1) {
		out = append(out, m[1]+" has no wheel for Python "+python+" on linux/"+arch.Go+"; setup.py never runs here; an owner or"+
			" admin may exclude the package in the project's settings")
	}
	return slices.Compact(out)
}
