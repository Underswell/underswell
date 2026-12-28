package toolchain

import (
	"slices"

	"underswell/internal/hostarch"
)

// Locked is a package a lock file locks in one version and surely without an environment marker, with the file names
// of its wheels.
type Locked struct {
	Name, Version string
	Wheels        []string
}

// PythonLocked is Python, passing over a minor for which a locked package surely has no wheel for the image when a
// lower admitted minor has one for all of them; the notice then names the minor passed over and that package. When no
// admitted minor has them all, the answer is Python's, and the preparation names the package.
func PythonLocked(ds []Declared, allowed []string, locked []Locked) (Need, []Notice, error) {
	first, err := Python(ds, allowed)
	if err != nil || first.Version == "" {
		return first, nil, err
	}
	sure := slices.DeleteFunc(slices.Clone(locked), func(p Locked) bool { return !surePackage(p, allowed) })
	miss, short := lacking(sure, first.Version)
	if !short {
		return first, nil, nil
	}
	rest, next := slices.Clone(allowed), first
	for {
		rest = slices.DeleteFunc(rest, func(m string) bool { return m == next.Version })
		if next, err = Python(ds, rest); err != nil {
			return first, nil, nil
		}
		if _, short := lacking(sure, next.Version); !short {
			d := first.From
			// Only checked text: two minors of the policy and the normalized name. Nothing is copied from the lock.
			return next, []Notice{{"the Python version", d.File, d.Line, "Python " + next.Version + " is taken, not " +
				first.Version + ": " + noWheel(hostarch.Here, distName(miss.Name), first.Version)}}, nil
		}
	}
}

func noWheel(arch hostarch.Arch, name, minor string) string {
	return "the locked " + name + " has no wheel for " + minor + " on linux/" + arch.Go
}

// surePackage reports whether the wheel names of p all read as its own and one of them fits an allowed minor: only such
// a package can rule a minor out.
func surePackage(p Locked, allowed []string) bool {
	some := false
	for _, w := range p.Wheels {
		if !wheelOf(w, p.Name, p.Version) {
			return false
		}
		some = some || slices.ContainsFunc(allowed, func(minor string) bool { fits, _ := wheelFits(w, minor); return fits })
	}
	return some
}

// lacking is the first package with no wheel for minor.
func lacking(ps []Locked, minor string) (Locked, bool) {
	for _, p := range ps {
		if !slices.ContainsFunc(p.Wheels, func(w string) bool { fits, _ := wheelFits(w, minor); return fits }) {
			return p, true
		}
	}
	return Locked{}, false
}
