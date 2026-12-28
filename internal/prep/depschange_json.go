package prep

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
)

// bom is the UTF-8 byte order mark that npm's own JSON reader skips before a package.json.
var bom = []byte{0xEF, 0xBB, 0xBF}

// specText is the spec of a dependency value for a report: "" when the dependency is absent, the string itself, or the JSON of
// what is no string.
func specText(v any, present bool) string {
	if s, ok := v.(string); ok || !present {
		return s
	}
	raw, _ := json.Marshal(v)
	return string(raw)
}

// union is the sorted keys of x and y.
func union(x, y map[string]any) []string {
	k := slices.Collect(maps.Keys(x))
	for n := range y {
		if _, in := x[n]; !in {
			k = append(k, n)
		}
	}
	slices.Sort(k)
	return k
}

// valueOf is the decoded value of raw, one JSON text with nothing after it: objects are object (members and their order), arrays
// []any, numbers json.Number (compared as written), and a key repeated in an object at any depth is a "duplicate" refusal. Text
// that is no valid JSON, or has malformed UTF-8 or an unpaired surrogate escape, is refused with the code bad, where names the file.
func valueOf(raw []byte, bad, where string) (any, error) {
	if !json.Valid(raw) {
		return nil, &DepsRefusal{bad, where, "it is not valid JSON"}
	}
	if !lossless(raw) {
		return nil, &DepsRefusal{bad, where, "it holds malformed UTF-8 or an unpaired surrogate escape"}
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	v, err := decodeValue(dec)
	if err != nil {
		return nil, err
	}
	return v, nil
}

func decodeValue(dec *json.Decoder) (any, error) {
	t, err := dec.Token()
	d, isDelim := t.(json.Delim)
	if err != nil || !isDelim {
		return t, err
	}
	if d == '[' {
		list := []any{}
		for dec.More() {
			v, err := decodeValue(dec)
			if err != nil {
				return nil, err
			}
			list = append(list, v)
		}
		_, err := dec.Token()
		return list, err
	}
	obj := object{M: map[string]any{}}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, err
		}
		k, _ := kt.(string)
		if _, dup := obj.M[k]; dup {
			return nil, &DepsRefusal{"duplicate", k, "the key is repeated"}
		}
		if obj.M[k], err = decodeValue(dec); err != nil {
			return nil, err
		}
		obj.Keys = append(obj.Keys, k)
	}
	_, err = dec.Token()
	return obj, err
}
