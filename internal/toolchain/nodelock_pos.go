package toolchain

import (
	"bytes"
	"encoding/json"
	"strings"
)

// keyPath joins the keys that lead to a place of a JSON document.
func keyPath(keys ...string) string { return strings.Join(keys, string(rune(0))) }

// jsonKeyLines gives the line of every object key of a JSON document, by the path of keys that leads to it (keyPath): the
// line is the one of that key itself, never of an earlier text that spells the same. A key given twice has the line of its
// last, as the decoder reads it. A document that does not decode gives what stood before the error.
func jsonKeyLines(data []byte) map[string]int {
	dec := json.NewDecoder(bytes.NewReader(data))
	lines, path := map[string]int{}, []string{}
	// each open container: 'k' an object that waits for a key, 'v' one that waits for a value, 'a' an array
	var stack []byte
	done := func() {
		if n := len(stack); n > 0 && stack[n-1] == 'v' {
			stack[n-1], path = 'k', path[:len(path)-1]
		}
	}
	for {
		tok, err := dec.Token()
		if err != nil {
			return lines
		}
		n := len(stack)
		if n > 0 && stack[n-1] == 'k' {
			if key, ok := tok.(string); ok {
				path = append(path, key)
				lines[keyPath(path...)] = lineAt(data, int(dec.InputOffset())-1)
				stack[n-1] = 'v'
			} else {
				stack = stack[:n-1]
				done()
			}
			continue
		}
		switch d, ok := tok.(json.Delim); {
		case !ok:
			done()
		case d == '{':
			stack = append(stack, 'k')
		case d == '[':
			stack = append(stack, 'a')
		default:
			stack = stack[:n-1]
			done()
		}
	}
}
