package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/storage"
)

// view is the run view (row 14), derived on read; the JSON route and the console show the same
// one. A settled attempt is read from the settled port only. An open one is shown from the
// progress port: running, the phase and the start time, and no result. An unknown or malformed
// id is ErrUnknown.
func (h *handler) view(ctx context.Context, id string) (RunView, error) {
	if !uuid.MatchString(id) {
		return RunView{}, ErrUnknown
	}
	v, settled, err := h.settledView(ctx, id)
	if settled || err != nil {
		return v, err
	}
	p, err := h.progress.Progress(ctx, id)
	switch {
	case errors.Is(err, storage.ErrUnknown):
		return RunView{}, ErrUnknown
	case err != nil:
		return RunView{}, fmt.Errorf("read progress: %w", err)
	}
	if p.Finished {
		// The settling statement closed the attempt between the two reads: read the result again
		// from the settled port, never from progress.
		v, settled, err := h.settledView(ctx, id)
		if !settled && err == nil {
			err = errors.New("finished attempt not settled")
		}
		return v, err
	}
	return RunView{AttemptID: p.ID, TaskID: p.TaskID, Running: true, Phase: p.Phase, StartedAt: p.StartedAt, Slot: p.Slot}, nil
}

// settledView reads a settled attempt and its ledger. It reports false, with no error, when the
// attempt is not settled.
func (h *handler) settledView(ctx context.Context, id string) (RunView, bool, error) {
	a, err := h.settled.Attempt(ctx, id)
	if errors.Is(err, storage.ErrNotSettled) {
		return RunView{}, false, nil
	}
	if err != nil {
		return RunView{}, false, fmt.Errorf("read settled attempt: %v", err)
	}
	records, err := h.settled.Ledger(ctx, id)
	if err != nil {
		return RunView{}, false, fmt.Errorf("read settled ledger: %v", err)
	}
	v := RunView{
		AttemptID: a.ID, TaskID: a.TaskID, Ordinal: a.Ordinal, Status: a.Status, Reason: a.Reason, Model: a.Model,
		FinalCommit: a.FinalCommit, Usage: json.RawMessage(a.Usage), StartedAt: a.StartedAt, EndedAt: a.EndedAt,
		SettledAt: a.SettledAt, Ledger: make([]Evidence, 0, len(records)),
	}
	for _, rec := range records {
		v.Ledger = append(v.Ledger, Evidence{Sequence: rec.Sequence, Revision: rec.Revision, Subject: rec.Subject, Kind: rec.Kind,
			Digest: rec.Digest, Payload: json.RawMessage(rec.Payload), RecordedAt: rec.RecordedAt})
	}
	j, err := h.settled.Verdict(ctx, id)
	switch {
	case errors.Is(err, storage.ErrNoVerdict):
	case err != nil:
		return RunView{}, false, fmt.Errorf("read verdict: %v", err)
	default:
		v.Judgment = &JudgmentView{Outcome: j.Outcome, Reason: j.Reason, Product: j.Product, Step: j.Step, Agree: j.Agree,
			Gates: json.RawMessage(j.Gates), EvidenceDigest: j.EvidenceDigest, SnapshotDigest: j.SnapshotDigest, JudgedAt: j.JudgedAt}
	}
	return v, true, nil
}

// run serves the run view as JSON.
func (h *handler) run(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	v, err := h.view(r.Context(), r.PathValue("id"))
	switch {
	case errors.Is(err, ErrUnknown):
		refuse(w, http.StatusNotFound, "unknown run")
	case err != nil:
		h.internal(w, "read run", err)
	case v.Running:
		writeJSON(w, http.StatusOK, map[string]any{
			"attempt_id": v.AttemptID, "task_id": v.TaskID, "state": "running", "phase": v.Phase, "started_at": stamp(v.StartedAt),
			"slot": v.Slot,
		})
	default:
		writeJSON(w, http.StatusOK, settledMap(v))
	}
}

type ledgerView struct {
	Sequence   int             `json:"sequence"`
	Revision   int             `json:"revision"`
	Subject    string          `json:"subject"`
	Kind       string          `json:"kind"`
	Digest     string          `json:"digest"`
	Payload    json.RawMessage `json:"payload"`
	RecordedAt string          `json:"recorded_at"`
}

type settledRunView struct {
	AttemptID   string          `json:"attempt_id"`
	TaskID      string          `json:"task_id"`
	State       string          `json:"state"`
	Ordinal     int             `json:"ordinal"`
	Status      string          `json:"status"`
	Reason      string          `json:"reason"`
	Model       string          `json:"model"`
	FinalCommit string          `json:"final_commit"`
	Usage       json.RawMessage `json:"usage"`
	StartedAt   string          `json:"started_at"`
	EndedAt     string          `json:"ended_at"`
	SettledAt   string          `json:"settled_at"`
	Ledger      []ledgerView    `json:"ledger"`
	Verdict     *judgmentJSON   `json:"verdict"`
}

type judgmentJSON struct {
	Outcome        string          `json:"outcome"`
	Reason         string          `json:"reason"`
	Product        string          `json:"product"`
	Step           string          `json:"step"`
	Agree          *bool           `json:"agree"`
	Gates          json.RawMessage `json:"gates"`
	EvidenceDigest string          `json:"evidence_digest"`
	SnapshotDigest string          `json:"snapshot_digest"`
	JudgedAt       string          `json:"judged_at"`
}

func settledJSON(v RunView) settledRunView {
	out := settledRunView{
		AttemptID: v.AttemptID, TaskID: v.TaskID, State: "settled", Ordinal: v.Ordinal, Status: v.Status, Reason: v.Reason, Model: v.Model,
		FinalCommit: v.FinalCommit, Usage: v.Usage, StartedAt: stamp(v.StartedAt), EndedAt: stamp(v.EndedAt),
		SettledAt: stamp(v.SettledAt), Ledger: make([]ledgerView, 0, len(v.Ledger)),
	}
	for _, e := range v.Ledger {
		out.Ledger = append(out.Ledger, ledgerView{Sequence: e.Sequence, Revision: e.Revision, Subject: e.Subject, Kind: e.Kind,
			Digest: e.Digest, Payload: e.Payload, RecordedAt: stamp(e.RecordedAt)})
	}
	if j := v.Judgment; j != nil {
		out.Verdict = &judgmentJSON{Outcome: j.Outcome, Reason: j.Reason, Product: j.Product, Step: j.Step, Agree: j.Agree, Gates: j.Gates,
			EvidenceDigest: j.EvidenceDigest, SnapshotDigest: j.SnapshotDigest, JudgedAt: stamp(j.JudgedAt)}
	}
	return out
}
