package prep

import (
	"bytes"
	"encoding/json"
)

// member is one key of a JSON object read from the parsed document: its value as written, where the value starts in the
// whole file and the line of the key.
type member struct {
	val   json.RawMessage
	start int
	line  int
}

// members reads the keys of the JSON object obj, which starts at offset base of raw. The position of each key comes from the
// decoder, never from a search of the text, so a name that appears earlier as a value or in another table cannot move it; a
// repeated key is the last one, as in the parsed map.
func members(raw []byte, obj json.RawMessage, base int) (map[string]member, bool) {
	dec := json.NewDecoder(bytes.NewReader(obj))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, false
	}
	out := map[string]member{}
	for dec.More() {
		t, err := dec.Token()
		k, ok := t.(string)
		if err != nil || !ok {
			return nil, false
		}
		line := lineOf(raw, base+int(dec.InputOffset())-1)
		var v json.RawMessage
		if dec.Decode(&v) != nil {
			return nil, false
		}
		out[k] = member{v, base + int(dec.InputOffset()) - len(v), line}
	}
	return out, true
}
