package prep

import (
	"encoding/json"
	"reflect"
	"slices"
	"strconv"
	"unicode/utf8"
)

// object is a decoded JSON object: its members, and the order they were written in.
type object struct {
	Keys []string
	M    map[string]any
}

// MarshalJSON gives the members, for a report of a spec that is no string.
func (o object) MarshalJSON() ([]byte, error) { return json.Marshal(o.M) }

// same reports whether the decoded values x and y are equal: objects by their members, and by the order of the members too (at
// every depth below) when ordered is set; numbers as written. The members of an object may mean a first match (overrides,
// exports, imports, typesVersions, a Jest moduleNameMapper, and others no list can name), so every key outside the two
// dependency tables is read in member order.
func same(x, y any, ordered bool) bool {
	switch a := x.(type) {
	case object:
		b, ok := y.(object)
		if !ok || len(a.M) != len(b.M) || ordered && !slices.Equal(a.Keys, b.Keys) {
			return false
		}
		for k, v := range a.M {
			if w, in := b.M[k]; !in || !same(v, w, ordered) {
				return false
			}
		}
		return true
	case []any:
		b, ok := y.([]any)
		if !ok || len(a) != len(b) {
			return false
		}
		for i := range a {
			if !same(a[i], b[i], ordered) {
				return false
			}
		}
		return true
	}
	return reflect.DeepEqual(x, y)
}

// unit is the value of the four hexadecimal digits at the start of b (json.Valid has seen them).
func unit(b []byte) uint64 {
	n, _ := strconv.ParseUint(string(b[:4]), 16, 32)
	return n
}

// lossless reports whether the valid JSON text raw decodes without loss: Go replaces malformed UTF-8 and an unpaired surrogate
// escape by U+FFFD, where Node tells them apart, so a text that has either is not read at all.
func lossless(raw []byte) bool {
	if !utf8.Valid(raw) {
		return false
	}
	in := false
	for i := 0; i < len(raw); i++ {
		switch c := raw[i]; {
		case !in:
			in = c == '"'
		case c == '"':
			in = false
		case c == bs && raw[i+1] == 'u':
			u := unit(raw[i+2:])
			i += 5
			if u >= 0xDC00 && u <= 0xDFFF {
				return false
			}
			if u >= 0xD800 && u <= 0xDBFF {
				if len(raw) < i+7 || raw[i+1] != bs || raw[i+2] != 'u' || unit(raw[i+3:]) < 0xDC00 || unit(raw[i+3:]) > 0xDFFF {
					return false
				}
				i += 6
			}
		case c == bs:
			i++
		}
	}
	return true
}
