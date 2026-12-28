package tdd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// wireFields reads raw as one JSON object of logical struct fields. Two keys that Go's decoder matches to one field (they are equal without
// case) are refused: the later value would silently replace the earlier one. Malformed JSON or another shape is left to the strict decoder
// (nil, nil). Names inside a map value, such as the expected files, are never read here: a file name is case sensitive.
func wireFields(raw []byte) (map[string]json.RawMessage, error) {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return nil, nil
	}
	keys := slices.Sorted(maps.Keys(m))
	for i, k := range keys {
		for _, o := range keys[i+1:] {
			if strings.EqualFold(k, o) {
				return nil, fmt.Errorf("repeated key %q, the same field as %q", o, k)
			}
		}
	}
	return m, nil
}

// wireBrief is the deps-files gate's own check of the brief before it takes it: one field of each name, and an explicit boolean given.
// Without it a brief of a version alone would read as given false, which selects the dependency mode.
func wireBrief(raw []byte) error {
	m, err := wireFields(raw)
	if err != nil {
		return fmt.Errorf("%s: %w", KindExpectedFiles, err)
	}
	if m == nil {
		return nil
	}
	for k, v := range m {
		if strings.EqualFold(k, "given") {
			if s := string(bytes.TrimSpace(v)); s != "true" && s != "false" {
				return fmt.Errorf("%s: given is %s, not true or false", KindExpectedFiles, s)
			}
			return nil
		}
	}
	return fmt.Errorf("%s: the brief has no given", KindExpectedFiles)
}

// wireManifest is the same check for a manifest and each of its entries: a digest spelled twice would make a changed file look unchanged.
func wireManifest(raw []byte) error {
	m, err := wireFields(raw)
	if err != nil {
		return fmt.Errorf("%s: %w", KindProtectedTests, err)
	}
	for k, v := range m {
		var es []json.RawMessage
		if !strings.EqualFold(k, "entries") || json.Unmarshal(v, &es) != nil {
			continue
		}
		for i, e := range es {
			if _, err := wireFields(e); err != nil {
				return fmt.Errorf("%s: entry %d: %w", KindProtectedTests, i, err)
			}
		}
	}
	return nil
}
