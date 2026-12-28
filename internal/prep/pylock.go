package prep

import (
	"errors"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
)

var sha256Form = regexp.MustCompile("^sha256:[0-9a-f]{64}$")

// PyLock converts a Python lock file, by its name, to the hashed requirement list of Pip(true) (design 4.3; uv,
// poetry and pdm never run). The engine then drops the admin's exclusions (Requirements) and renders the list at
// /tmp/uw/requirements.txt.
func PyLock(file string, data []byte) (string, error) {
	list, _, err := PyLockAt(file, data, "")
	return list, err
}

// PyLockAt is PyLock for the sandbox at Python python (3.13): of a package a uv.lock locks in several versions it
// takes the one whose resolution-markers hold there, and says which in note.
func PyLockAt(file string, data []byte, python string) (list, note string, err error) {
	var pkgs []lockPkg
	switch path.Base(file) {
	case "Pipfile.lock":
		pkgs, err = pipfileLock(data)
	case "uv.lock", "poetry.lock", "pdm.lock":
		pkgs, err = tomlLock(path.Base(file), string(data))
		if err == nil && path.Base(file) == "uv.lock" && python != "" {
			pkgs, note, err = uvForks(string(data), pkgs, python)
		}
	default:
		err = errors.New("not a lock file")
	}
	if err == nil {
		list, err = hashedList(pkgs)
	}
	if err != nil {
		return "", "", &lockError{"prep: the lock file " + file + ": " + err.Error()}
	}
	return list, note, nil
}

// hashedList is one line per package, sorted by PEP 503 name: "name==version ; marker --hash=sha256:...". A package
// locked twice differently, without one exact version, or without a sha256, is refused by name.
func hashedList(pkgs []lockPkg) (string, error) {
	lines := map[string]string{}
	for _, p := range pkgs {
		var hs []string
		for _, h := range p.hashes {
			if sha256Form.MatchString(h) && !slices.Contains(hs, "--hash="+h) {
				hs = append(hs, "--hash="+h)
			}
		}
		slices.Sort(hs)
		n, l := normal(p.name), normal(p.name)+"=="+p.version
		if p.marker != "" {
			l += " ; " + p.marker
		}
		l += " " + strings.Join(hs, " ")
		switch {
		case reqName.FindString(p.name) != p.name || p.version == "" || strings.ContainsAny(p.version, " ;,=<>!~*@"):
			return "", errors.New(p.name + " " + p.version + " is not one exact version")
		case len(hs) == 0:
			return "", errors.New(p.name + " " + p.version + " has no sha256")
		case lines[n] != "" && lines[n] != l:
			return "", errors.New(p.name + " is locked twice, differently (a forked resolution is not converted)")
		}
		lines[n] = l
	}
	return strings.Join(slices.Sorted(maps.Values(lines)), nl) + nl, nil
}
