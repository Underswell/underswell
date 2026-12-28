package prep

import "bytes"

// CheckDepsChange judges what an agent did to the root of a project, before and after. It accepts only a change of the tables
// dependencies and devDependencies in which every added or changed spec is an exact registry version of a valid package name, and
// gives the changes sorted by table and name. Every other key of package.json must be equal (white space, string escapes and the order of the top-level keys are
// not a change; the order of the members below a key is), the lock file must be byte-equal (the agent never writes it), no name may be in both tables afterwards and at least one
// dependency must change. A spec whose decoded value did not change is left as it is, whatever it is: the plan stage checked it (objects compare by decoded value). Any other case
// is a *DepsRefusal.
func CheckDepsChange(before, after DepsFiles) ([]DepChange, error) {
	a, err := manifestOf(before)
	if err != nil {
		return nil, err
	}
	b, err := manifestOf(after)
	if err != nil {
		return nil, err
	}
	if err := sameOtherKeys(a, b); err != nil {
		return nil, err
	}
	if before.HasLock != after.HasLock || !bytes.Equal(before.Lock, after.Lock) {
		return nil, &DepsRefusal{"lock", "package-lock.json", "the agent changed the lock file: only Underswell writes it"}
	}
	var out []DepChange
	seen, known := map[string]bool{}, map[string]bool{}
	tabs := make([][2]map[string]any, len(depsSections))
	for i, sec := range depsSections {
		x, err := tableOf(a, sec)
		if err != nil {
			return nil, err
		}
		y, err := tableOf(b, sec)
		if err != nil {
			return nil, err
		}
		tabs[i] = [2]map[string]any{x, y}
		for n := range x {
			known[n] = true
		}
	}
	for i, sec := range depsSections {
		x, y := tabs[i][0], tabs[i][1]
		for _, n := range union(x, y) {
			_, in := y[n]
			if in && seen[n] {
				return nil, &DepsRefusal{"both", n, "the package is in dependencies and in devDependencies"}
			}
			seen[n] = seen[n] || in
			c, changed, err := compareDep(sec, n, x, y, known[n])
			if err != nil {
				return nil, err
			}
			if changed {
				out = append(out, c)
			}
		}
	}
	if len(out) == 0 {
		return nil, &DepsRefusal{"none", "", "no dependency changed"}
	}
	return out, nil
}
