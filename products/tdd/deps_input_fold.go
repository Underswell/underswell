package tdd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// noFoldedRepeat refuses a top-level key that names the field of an earlier key: Go's decoder matches field names without regard
// to case (bytes.EqualFold), so the later value would silently replace the earlier one. Malformed JSON is left to the decoder's
// own error. The refusal names the input kind, as every refusal of decode does.
func noFoldedRepeat(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return nil
	}
	var seen []string
	for d.More() {
		t, err := d.Token()
		key, ok := t.(string)
		if err != nil || !ok {
			return nil
		}
		if i := slices.IndexFunc(seen, func(s string) bool { return strings.EqualFold(s, key) }); i >= 0 {
			if seen[i] == key {
				return fmt.Errorf("%s: repeated key %q", KindReactDependencies, key)
			}
			return fmt.Errorf("%s: repeated key %q, the same field as %q", KindReactDependencies, key, seen[i])
		}
		seen = append(seen, key)
		var skip json.RawMessage
		if d.Decode(&skip) != nil {
			return nil
		}
	}
	return nil
}
