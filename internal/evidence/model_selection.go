package evidence

import (
	"encoding/json"
	"errors"
	"fmt"
)

// The model-selection entry. The engine writes it, the verifier's model check judges it and the API
// shows it; each decodes it here.
const (
	// KindModelSelection is the entry's kind.
	KindModelSelection = "model-selection"
	// UnitFlagRevision is the revision an attempt opened with no selection names: it runs on the
	// unit's model, and its digest is empty.
	UnitFlagRevision = "unit-flag"
)

// ModelSelection is the entry's payload: what the attempt ran with, its product key and role, the
// revision its task binds by id, or UnitFlagRevision, and that revision's digest.
type ModelSelection struct{ Runtime, Product, Role, Model, Effort, Revision, Digest string }

// selectionKeys are the payload's seven keys.
var selectionKeys = []string{"runtime", "product", "role", "model", "effort", "revision", "digest"}

// DecodeModelSelection decodes a payload of exactly the seven keys, each a string.
func DecodeModelSelection(payload []byte) (ModelSelection, error) {
	var m map[string]any
	if err := json.Unmarshal(payload, &m); err != nil {
		return ModelSelection{}, fmt.Errorf("the model-selection payload does not decode: %w", err)
	}
	v := map[string]string{}
	for _, k := range selectionKeys {
		s, ok := m[k].(string)
		if !ok {
			return ModelSelection{}, fmt.Errorf("the model-selection payload has no string %s", k)
		}
		v[k] = s
	}
	if len(m) != len(selectionKeys) {
		return ModelSelection{}, errors.New("the model-selection payload has a key besides the seven")
	}
	return ModelSelection{Runtime: v["runtime"], Product: v["product"], Role: v["role"], Model: v["model"],
		Effort: v["effort"], Revision: v["revision"], Digest: v["digest"]}, nil
}
