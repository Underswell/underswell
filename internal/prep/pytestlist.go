package prep

import (
	"errors"
	"strings"

	"underswell/internal/hostarch"
)

// A requirement as pip reads it: its name in PEP 503 form, its marker, and whether its line sets hashes.
type listedReq struct {
	name, marker string
	hashes       bool
}

// listedRequirements are the requirements of a rendered list as pip reads it (pipLines): the lines of a continuation joined with
// nothing between them, a comment cut off, and the options of a line (a hash) taken off its marker.
func listedRequirements(list string) []listedReq {
	var out []listedReq
	for _, l := range pipLines(list) {
		args, opts := splitOptions(l.Text)
		hashes := setsHash(opts)
		switch m := reqName.FindString(args); {
		case l.Text == "":
		case m == "":
			out = append(out, listedReq{hashes: hashes})
		default:
			r := listedReq{name: normal(m), hashes: hashes}
			if i := strings.Index(args[len(m):], ";"); i >= 0 {
				r.marker = strings.TrimSpace(args[len(m)+i+1:])
			}
			out = append(out, r)
		}
	}
	return out
}

// setsHash says whether the options of a line set a hash: --hash, with its value after an equals sign or a space, or an
// abbreviation of it that pip's option parser takes (--has=).
func setsHash(opts string) bool {
	for _, w := range strings.Fields(opts) {
		name, _, _ := strings.Cut(w, "=")
		if len(name) > 2 && strings.HasPrefix("--hash", name) {
			return true
		}
	}
	return false
}

// effectiveNames are the distributions the list installs on the sandbox at python: the requirements whose marker holds. A marker
// that cannot be evaluated is an error: whether the list names the distribution is not known.
func effectiveNames(list, python string) (names []string, hashed bool, err error) {
	for _, r := range listedRequirements(list) {
		hashed = hashed || r.hashes
		if r.name == "" {
			continue
		}
		ok := true
		if r.marker != "" {
			if ok, err = markerHolds(r.marker, python); err != nil {
				return nil, false, unreadMarker(hostarch.Here, r, python, err)
			}
		}
		if ok {
			names = append(names, r.name)
		}
	}
	return names, hashed, nil
}

// unreadMarker is the error of a requirement whose marker cannot be evaluated for a sandbox of arch.
func unreadMarker(arch hostarch.Arch, r listedReq, python string, err error) error {
	return errors.New("prep: the requirement " + r.name + " has the marker " + r.marker + ", which cannot be read for linux/" + arch.Go + " on Python " + python + ": " + err.Error())
}
