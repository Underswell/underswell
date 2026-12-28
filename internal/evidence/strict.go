package evidence

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
)

var digestForm = regexp.MustCompile("^sha256:[0-9a-f]{64}$")

// object is the strict decoder of the dynamic sandbox's entries: payload is one JSON object with exactly keys, the
// value of each decoded into the field of the same index (a pointer to a string, bool, number, list or map of these).
func object(payload []byte, keys []string, fields ...any) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(payload, &m); err != nil {
		return err
	}
	if len(m) != len(keys) {
		return errors.New("its keys are not exactly " + strings.Join(keys, ", "))
	}
	for i, k := range keys {
		raw, ok := m[k]
		if !ok {
			return errors.New("it has no key " + k)
		}
		if err := json.Unmarshal(raw, fields[i]); err != nil {
			return errors.New(k + ": " + err.Error())
		}
	}
	return nil
}

// encode is the JSON object of keys and fields (pointers), the form object decodes.
func encode(keys []string, fields []any) ([]byte, error) {
	m := map[string]any{}
	for i, k := range keys {
		m[k] = fields[i]
	}
	return json.Marshal(m)
}
