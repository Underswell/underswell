package toolchain

import (
	"strconv"
	"strings"
)

// NodeMajor is the Node major a project needs: the highest of allowed (the policy's, each a major) that every
// declaration admits. An exact pin (.nvmrc, volta) admits its own major; engines.node is a range read by major, so a
// bound with minor parts (>=20.3, <22.1) is taken at its major. From is the first declaration. No declaration gives
// the zero Need (the policy's default); a form that cannot be read, or no allowed major that fits, is refused.
func NodeMajor(ds []Declared, allowed []string) (Need, error) {
	var declared []Declared
	for _, d := range ds {
		if d.Ecosystem == "node" && (d.What == "node" || d.What == "node-range") {
			declared = append(declared, d)
		}
	}
	if len(declared) == 0 {
		return Need{}, nil
	}
	best, found := -1, ""
	for _, a := range allowed {
		n, err := strconv.Atoi(a)
		if err != nil {
			return Need{}, &Refusal{"the policy's Node " + a, "toolchain-policy", 0, "it is not a major version"}
		}
		fits := true
		for _, d := range declared {
			ok, err := admitsNode(d, n)
			if err != nil {
				return Need{}, &Refusal{"the Node version " + d.Value, d.File, d.Line, err.Error()}
			}
			fits = fits && ok
		}
		if fits && n > best {
			best, found = n, a
		}
	}
	if found == "" {
		d := declared[0]
		return Need{}, &Refusal{"the Node version " + d.Value, d.File, d.Line, "no Node the policy allows (" + strings.Join(allowed, ", ") + ") satisfies every declared version"}
	}
	from := declared[0]
	for _, d := range declared {
		if d.What == "node" {
			from = d
			break
		}
	}
	return Need{"node", "node", found, from.What == "node", from}, nil
}

// admitsNode reports whether the declaration admits the major: an exact pin its own, a range when one of its
// alternatives (split at ||) holds every comparator.
func admitsNode(d Declared, major int) (bool, error) {
	if d.What == "node" {
		n, err := strconv.Atoi(strings.SplitN(d.Value, ".", 2)[0])
		return n == major, err
	}
	for _, alt := range strings.Split(d.Value, "||") {
		ok := true
		for _, c := range strings.Fields(alt) {
			good, err := comparator(c, major)
			if err != nil {
				return false, err
			}
			ok = ok && good
		}
		if ok {
			return true, nil
		}
	}
	return false, nil
}
