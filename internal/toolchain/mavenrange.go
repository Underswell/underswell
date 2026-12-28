package toolchain

import (
	"regexp"
	"strconv"
	"strings"
)

var dotted = regexp.MustCompile("^[0-9]+([.][0-9]+)*$")

// inRange reports whether version v lies in a Maven range: a bare version is a minimum (the enforcer's reading), else
// bracketed ranges joined by commas, [ and ] inclusive, ( and ) exclusive, an empty bound open. ok is false for a form
// it does not read.
func inRange(v, spec string) (in, ok bool) {
	if dotted.MatchString(spec) {
		return compareVersions(v, spec) >= 0, true
	}
	for spec != "" {
		end := strings.IndexAny(spec, "])")
		if end < 0 || spec[0] != '[' && spec[0] != '(' {
			return false, false
		}
		lo, hi, two := strings.Cut(spec[1:end], ",")
		if !two {
			hi = lo
		}
		if lo != "" && !dotted.MatchString(lo) || hi != "" && !dotted.MatchString(hi) || lo+hi == "" {
			return false, false
		}
		cl, ch := compareVersions(v, lo), compareVersions(v, hi)
		if (lo == "" || cl > 0 || cl == 0 && spec[0] == '[') && (hi == "" || ch < 0 || ch == 0 && spec[end] == ']') {
			in = true
		}
		spec = strings.TrimPrefix(spec[end+1:], ",")
	}
	return in, true
}

// compareVersions compares dotted numbers, a missing part as 0.
func compareVersions(a, b string) int {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(as), len(bs)) {
		var x, y int
		if i < len(as) {
			x, _ = strconv.Atoi(as[i])
		}
		if i < len(bs) {
			y, _ = strconv.Atoi(bs[i])
		}
		if x != y {
			return x - y
		}
	}
	return 0
}
