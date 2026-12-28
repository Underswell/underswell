package api

import (
	"encoding/json"

	"underswell/internal/evidence"
	"underswell/internal/storage"
)

// A settled run and each phase show the role, the runtime and the revision of the attempt's
// model-selection entry, each null without one.

// settledMap is the settled run JSON (settledJSON, unchanged) with the three keys of its selection.
// Its keys hold the encoded values as they are, so every payload's bytes pass through unchanged.
func settledMap(v RunView) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	if raw, err := json.Marshal(settledJSON(v)); err == nil {
		_ = json.Unmarshal(raw, &out)
	}
	for k, val := range selectionFields(v.Ledger) {
		out[k] = val
	}
	out["verification"], _ = json.Marshal(map[string]string{"method": verification(v)})
	return out
}

// selectionFields are role, runtime and revision of the ledger's one model-selection entry that
// decodes, or null each.
func selectionFields(ledger []Evidence) map[string]json.RawMessage {
	null := json.RawMessage("null")
	out := map[string]json.RawMessage{"role": null, "runtime": null, "revision": null, "effort": null}
	var found []Evidence
	for _, e := range ledger {
		if e.Kind == evidence.KindModelSelection {
			found = append(found, e)
		}
	}
	if len(found) != 1 {
		return out
	}
	s, err := evidence.DecodeModelSelection(found[0].Payload)
	if err != nil {
		return out
	}
	for k, val := range map[string]string{"role": s.Role, "runtime": s.Runtime, "revision": s.Revision, "effort": s.Effort} {
		out[k], _ = json.Marshal(val)
	}
	return out
}

// ledgerEvidence is a settled ledger as the run view holds it, for selectionFields.
func ledgerEvidence(recs []storage.LedgerRecord) []Evidence {
	out := make([]Evidence, 0, len(recs))
	for _, r := range recs {
		out = append(out, Evidence{Sequence: r.Sequence, Revision: r.Revision, Subject: r.Subject, Kind: r.Kind, Digest: r.Digest,
			Payload: json.RawMessage(r.Payload), RecordedAt: r.RecordedAt})
	}
	return out
}
