package prep

import (
	"bytes"
	"slices"
)

// manifestOf is the top-level keys of a package.json (its BOM skipped), read with the size cap.
func manifestOf(f DepsFiles) (map[string]any, error) {
	if len(f.Manifest) > MaxManifestBytes {
		return nil, &DepsRefusal{"too-large", "package.json", "it is larger than the cap"}
	}
	v, err := valueOf(bytes.TrimPrefix(f.Manifest, bom), "invalid", "package.json")
	if err != nil {
		return nil, err
	}
	top, ok := v.(object)
	if !ok {
		return nil, &DepsRefusal{"invalid", "package.json", "it is not a JSON object"}
	}
	return top.M, nil
}

// tableOf is one dependency table of a manifest (nil when the key is absent); a table that is no object is refused.
func tableOf(top map[string]any, sec string) (map[string]any, error) {
	v, ok := top[sec]
	t, isObj := v.(object)
	if ok && !isObj {
		return nil, &DepsRefusal{"table", sec, "it is not a JSON object"}
	}
	return t.M, nil
}

// sameOtherKeys refuses the first key (in name order) outside the two tables whose decoded value is not equal in a and b; the order of
// the members is part of the value, at every depth (only the order of the top-level keys is free).
func sameOtherKeys(a, b map[string]any) error {
	for _, k := range union(a, b) {
		x, okx := a[k]
		y, oky := b[k]
		if !slices.Contains(depsSections, k) && (okx != oky || !same(x, y, true)) {
			return &DepsRefusal{"other-key", k, "only dependencies and devDependencies may change"}
		}
	}
	return nil
}
