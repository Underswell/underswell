package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"underswell/internal/sandbox"
	"underswell/internal/storage"
)

// The POST's request and its checks. 422: a value or reason outside the rule, or the current value; 409: prev_id moved,
// or confirm_needed when no attempt could start now unless confirm is true (a confirmed override, not a refusal).

type sandboxRequest struct {
	PrevID, ScratchBytes int64
	Reason               string
	Confirm              bool
}

// parseSandboxRequest takes exactly prev_id, reason, scratch_bytes and confirm.
func parseSandboxRequest(raw map[string]json.RawMessage) (req sandboxRequest, err error) {
	if len(raw) != 4 || raw["prev_id"] == nil || raw["reason"] == nil || raw["scratch_bytes"] == nil || raw["confirm"] == nil {
		return req, errors.New("the request needs exactly prev_id, reason, scratch_bytes and confirm")
	}
	for key, into := range map[string]any{"prev_id": &req.PrevID, "reason": &req.Reason, "scratch_bytes": &req.ScratchBytes, "confirm": &req.Confirm} {
		if err = json.Unmarshal(raw[key], into); err != nil {
			return req, err
		}
	}
	return req, nil
}

// SandboxRefusal is a revision the API refused: the status and the body the POST route answers.
type SandboxRefusal struct {
	Status  int
	Body    map[string]any
	Already bool // the asked value is the current one: nothing was left to do
}

func (e *SandboxRefusal) Error() string { return fmt.Sprint(e.Body["error"]) }

func refusal(status int, reason string, more ...any) *SandboxRefusal {
	b := map[string]any{"error": reason}
	for i := 0; i+1 < len(more); i += 2 {
		b[more[i].(string)] = more[i+1]
	}
	return &SandboxRefusal{Status: status, Body: b}
}

const sandboxThere = "the sandbox settings already have this value"

// checkSandbox checks a revision against the current one and the measure before the write.
func checkSandbox(req sandboxRequest, cur storage.StoredSandboxSettings, m SandboxMeasure) error {
	switch {
	case len(req.Reason) < 1 || len(req.Reason) > 512:
		return refusal(http.StatusUnprocessableEntity, "reason must be 1 to 512 bytes")
	case sandbox.CheckScratchBytes(req.ScratchBytes) != nil:
		return refusal(http.StatusUnprocessableEntity, "scratch_bytes must be whole MiB from 1 GiB to 1 TiB")
	case req.PrevID != cur.ID:
		return refusal(http.StatusConflict, "the sandbox settings moved: read them again")
	case req.ScratchBytes == cur.ScratchBytes:
		there := refusal(http.StatusUnprocessableEntity, sandboxThere)
		there.Already = true
		return there
	case m.Disk != nil && !req.Confirm && req.ScratchBytes+sandbox.ScratchReserveBytes > m.Disk.AvailBytes:
		return refusal(http.StatusConflict, "confirm_needed", "scratch_bytes", req.ScratchBytes, "reserve_bytes", sandbox.ScratchReserveBytes, "avail_bytes", m.Disk.AvailBytes)
	}
	return nil
}
