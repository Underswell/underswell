package evidence

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strconv"
)

// maxLockDepth is how deep a payload may nest (its own shape needs two levels).
const maxLockDepth = 8

// topKeys reads payload as one JSON object and gives its keys; it refuses a key repeated at any depth, nesting past maxLockDepth,
// a text that is no object, data after it.
func topKeys(payload []byte) ([]string, error) {
	dec := json.NewDecoder(bytes.NewReader(payload))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, errors.New("it is not one JSON object")
	}
	var top []string
	if err := walkObject(dec, 0, &top); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("it has data after the object")
	}
	return top, nil
}

// walkObject reads the members and closing brace of an object; top, if set, collects its keys.
func walkObject(dec *json.Decoder, depth int, top *[]string) error {
	seen := map[string]bool{}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		key, _ := tok.(string)
		if seen[key] {
			return errors.New("the key " + show(key) + " is repeated")
		}
		seen[key] = true
		if top != nil {
			*top = append(*top, key)
		}
		if err := walkValue(dec, depth+1); err != nil {
			return err
		}
	}
	_, err := dec.Token()
	return err
}

// walkValue reads one value and what is inside it.
func walkValue(dec *json.Decoder, depth int) error {
	tok, err := dec.Token()
	if err != nil {
		return errors.New("it is not valid JSON or has a number out of range")
	}
	d, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	if depth > maxLockDepth {
		return errors.New("it is nested too deep")
	}
	if d == '{' {
		return walkObject(dec, depth, nil)
	}
	for dec.More() {
		if err := walkValue(dec, depth+1); err != nil {
			return err
		}
	}
	_, err = dec.Token()
	return err
}

// checkKeys refuses a key of got not in want, or of want not in got.
func checkKeys(got, want []string) error {
	for _, k := range got {
		if !slices.Contains(want, k) {
			return errors.New("has the unknown key " + show(k))
		}
	}
	for _, k := range want {
		if !slices.Contains(got, k) {
			return errors.New("has no key " + k)
		}
	}
	return nil
}

// show quotes at most 40 bytes of s, for a message.
func show(s string) string {
	if len(s) > 40 {
		s = s[:40] + "..."
	}
	return strconv.Quote(s)
}

// hasNull reports whether raw is a list holding a null (the standard decoder makes it "").
func hasNull(raw json.RawMessage) bool {
	var list []json.RawMessage
	return json.Unmarshal(raw, &list) == nil && slices.ContainsFunc(list, func(e json.RawMessage) bool { return string(e) == "null" })
}
