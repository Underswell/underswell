package authweb

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
)

// bodyMembers gives the members of the body, which is one object in which no object names a member twice (the decoder
// would keep the later one). The body is left to be read again.
func bodyMembers(r *http.Request) (map[string]json.RawMessage, error) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	var members map[string]json.RawMessage
	if err := json.Unmarshal(raw, &members); err != nil || members == nil {
		return nil, errors.New("not a JSON object")
	}
	return members, namedOnce(json.NewDecoder(bytes.NewReader(raw)))
}

// namedOnce reads one value of a text already found to be JSON.
func namedOnce(d *json.Decoder) error {
	t, err := d.Token()
	if err != nil {
		return err
	}
	open, ok := t.(json.Delim)
	if !ok {
		return nil
	}
	seen := map[string]bool{}
	for d.More() {
		if open == '{' {
			name, err := d.Token()
			if err != nil {
				return err
			}
			// the decoder into a struct takes a name in any case for the same member
			s, _ := name.(string)
			s = string(bytes.ToLower([]byte(s)))
			if seen[s] {
				return errors.New("a member named twice")
			}
			seen[s] = true
		}
		if err := namedOnce(d); err != nil {
			return err
		}
	}
	_, err = d.Token()
	return err
}

// decodeExact reads a body with every required member, none of them null, and no others than the optional ones.
func decodeExact(r *http.Request, v any, required []string, optional ...string) error {
	members, err := bodyMembers(r)
	if err != nil {
		return err
	}
	for _, name := range required {
		if value, ok := members[name]; !ok || string(value) == "null" {
			return errors.New("a member is missing")
		}
	}
	for name := range members {
		if !slices.Contains(required, name) && !slices.Contains(optional, name) {
			return errors.New("an unknown member")
		}
	}
	return decodeObject(r, v)
}
