package toolchain

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"underswell/internal/hostarch"
)

var (
	// wheelName is distribution-version[-build]-python-abi-platform.whl; a build tag starts with a digit, and the last
	// three are dotted tag sets.
	wheelName = regexp.MustCompile("^([A-Za-z0-9](?:[A-Za-z0-9._]*[A-Za-z0-9])?)-([A-Za-z0-9_.!+]+)(?:-[0-9][A-Za-z0-9_.]*)?" +
		strings.Repeat("-([A-Za-z0-9_]+(?:[.][A-Za-z0-9_]+)*)", 3) + "[.]whl$")
	distRuns = regexp.MustCompile("[-_.]+")
)

// distName is the normalized name of a distribution (PEP 503).
func distName(s string) string { return strings.ToLower(distRuns.ReplaceAllString(s, "-")) }

// wheelOf reports whether file reads as a wheel name of the locked package: its distribution and version are those.
func wheelOf(file, name, version string) bool {
	m := wheelName.FindStringSubmatch(file)
	return m != nil && distName(m[1]) == distName(name) && strings.EqualFold(m[2], strings.ReplaceAll(version, "-", "_"))
}

// wheelFits reads the tags of a wheel file name, without regard to case as pip does, and reports whether CPython minor
// (X.Y) on the image installs it, and whether the name is readable.
func wheelFits(file, minor string) (fits, readable bool) {
	return wheelFitsOn(hostarch.Here, file, minor)
}

func wheelFitsOn(arch hostarch.Arch, file, minor string) (fits, readable bool) {
	w := wheelName.FindStringSubmatch(file)
	m := pyMinor.FindStringSubmatch(minor)
	if w == nil || m == nil {
		return false, false
	}
	x, _ := strconv.Atoi(m[1])
	y, _ := strconv.Atoi(m[2])
	set := func(s string) []string { return strings.Split(strings.ToLower(s), ".") }
	if !slices.ContainsFunc(set(w[5]), func(t string) bool { return imagePlatform(arch, t) }) {
		return false, true
	}
	for _, py := range set(w[3]) {
		for _, abi := range set(w[4]) {
			if tagFits(py, abi, x, y) {
				return true, true
			}
		}
	}
	return false, true
}
