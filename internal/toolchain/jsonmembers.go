package toolchain

import (
	"bytes"
	"encoding/json"
	"errors"
)

// member is one property of a JSON object: its value, the offset of the value in the file and the line of its name.
type member struct {
	raw  json.RawMessage
	at   int
	line int
}

// members reads the object raw, which starts at offset at of data, by exact property names, the first of a repeated
// name winning, as dotnet reads global.json. A null has no members; any other value than an object is an error.
func members(data []byte, raw json.RawMessage, at int) (map[string]member, error) {
	out := map[string]member{}
	dec := json.NewDecoder(bytes.NewReader(raw))
	open, err := dec.Token()
	if err != nil || open == nil {
		return out, err
	}
	if open != json.Delim('{') {
		return nil, errors.New("it is not a JSON object")
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, err
		}
		line := lineAt(data, at+int(dec.InputOffset()))
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		if name, ok := key.(string); ok && out[name].line == 0 {
			out[name] = member{v, at + int(dec.InputOffset()) - len(v), line}
		}
	}
	return out, nil
}
