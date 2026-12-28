package plan

import (
	"bytes"
	"encoding/json"
)

// The keys of an entry input that has lists, each with the kind of its value (see plain). Its arrays are sets: the
// workflows take them sorted only, and the Planner cannot check the order before its attempt ends.
var entryKinds = map[string]byte{
	"version": '0', "required_test": '"', "language": '"',
	"baseline_tests": '[', "test_paths": '[', "implementation": '[',
}

// inOrder returns input with its name lists sorted, when the whole object is plain; else input as it is. One choice for
// all lists: with one field that a decoder may read otherwise, nothing is sorted.
func inOrder(input []byte) []byte {
	if !plain(input, entryKinds) {
		return input
	}
	output := bytes.Clone(input)
	d := json.NewDecoder(bytes.NewReader(input))
	d.Token() // cannot fail below: the input is plain
	for d.More() {
		key, _ := d.Token()
		var value json.RawMessage
		d.Decode(&value)
		if name, _ := key.(string); entryKinds[name] == '[' {
			end := int(d.InputOffset())
			sortNames(output[end-len(value) : end])
		}
	}
	return output
}
