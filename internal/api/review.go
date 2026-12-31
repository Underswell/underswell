package api

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"underswell/internal/auth"
	"underswell/internal/did"
	"underswell/internal/position"
	"underswell/internal/storage"
)

// Step 5 part 1: the review projection (D1, shared by the console and the human CLI over this API),
// the owner's decision and its read.
//
//	GET /api/tasks/{id}/candidate the review projection; a read of settled data only POST
//	/api/tasks/{id}/decisions approve or reject one exact candidate and target GET
//	/api/decisions/{id} a settled decision
//
// The decision's actor is the authenticated principal, never a request field. The database
// trigger is the one authority on the binding (data-flow contract row 36); the projection only
// shows why a candidate is not approvable.

// Candidate states, in the projection's "state".
const (
	StateNoTarget      = "no-target"      // the task has no landing target: no review or decision state
	StateRunning       = "running"        // the task has an open attempt: its workflow is not complete
	StateJudging       = "judging"        // the final attempt is settled and its verdict not yet written
	StateNoCandidate   = "no-candidate"   // no settled attempt
	StateNotApprovable = "not-approvable" // the final attempt cannot be approved; "refusals" says why
	StateApprovable    = "approvable"
	StateDecided       = "decided" // the task has its one decision
)

// Binding is the complete versioned identity of a candidate and its target. The projection shows
// it; the CLI and the console send it back unchanged with the action.
type Binding struct {
	AttemptID        string `json:"attempt_id"`
	FinalCommit      string `json:"final_commit"`
	VerdictRevision  int    `json:"verdict_revision"`
	EvidenceDigest   string `json:"evidence_digest"`
	SnapshotDigest   string `json:"snapshot_digest"`
	TargetRepository string `json:"target_repository"`
	TargetRef        string `json:"target_ref"`
	ExpectedOld      string `json:"expected_old"`
	ReviewDigest     string `json:"review_digest"`
}

// CandidateView is the review projection, derived on read.
type CandidateView struct {
	TaskID     string
	BaseCommit string
	Target     storage.Target
	State      string
	Refusals   []string
	Run        *RunView // the final attempt, with its evidence and verdict
	Phases     []position.Phase
	Review     *storage.StoredReviewArtifact
	Binding    *Binding // set when the state is approvable
	Decision   *storage.StoredDecision
	Landing    *storage.StoredLandingResult // the landing result of Decision, when there is one
	Provenance *Provenance                  // set for a rebuilt candidate (lanes B)
	RebuiltAs  string                       // the newest rebuild task of this task, "" for none

	// Instruction and ProductInput are the stored task's (console v2 S1a: the list's label and product).
	Instruction  string
	ProductInput []byte
}

// candidateView reads the projection of a task. An unknown or malformed id is ErrUnknown.
func (h *handler) candidateView(ctx context.Context, id string) (CandidateView, error) {
	if !uuid.MatchString(id) {
		return CandidateView{}, ErrUnknown
	}
	t, err := h.tasks.Task(ctx, id)
	switch {
	case errors.Is(err, storage.ErrTaskNotFound):
		return CandidateView{}, ErrUnknown
	case err != nil:
		return CandidateView{}, fmt.Errorf("read task: %w", err)
	}
	v := CandidateView{TaskID: t.ID, BaseCommit: t.BaseCommit, Target: t.Target, State: StateNoTarget, Instruction: t.Instruction,
		ProductInput: t.ProductInput}
	if v.Provenance, err = h.provenance(ctx, id); err != nil {
		return CandidateView{}, err
	}
	if t.Target == (storage.Target{}) {
		return v, nil
	}
	if v.RebuiltAs, err = h.rebuiltAs(ctx, id); err != nil {
		return CandidateView{}, err
	}
	d, err := h.settled.TaskDecision(ctx, id)
	switch {
	case err == nil:
		v.Decision = &d
	case !errors.Is(err, storage.ErrNoDecision):
		return CandidateView{}, fmt.Errorf("read decision: %w", err)
	}
	// Recorded limit 37: the candidate view shows its decision's landing. (checked)
	if v.Decision != nil {
		res, err := h.settled.LandingResult(ctx, v.Decision.ID)
		switch {
		case err == nil:
			v.Landing = &res
		case !errors.Is(err, storage.ErrNoLandingResult):
			return CandidateView{}, fmt.Errorf("read landing result: %w", err)
		}
	}
	open, err := h.progress.TaskOpen(ctx, id)
	if err != nil {
		return CandidateView{}, err
	}
	final, err := h.settled.FinalAttempt(ctx, id)
	switch {
	case errors.Is(err, storage.ErrNotSettled):
		v.State = StateNoCandidate
		if open {
			v.State = StateRunning
		}
		return v, nil
	case err != nil:
		return CandidateView{}, fmt.Errorf("read final attempt: %w", err)
	}
	run, _, err := h.settledView(ctx, final.ID)
	if err != nil {
		return CandidateView{}, err
	}
	v.Run = &run
	// A1a S5: the candidate view lists every settled phase of its task. (checked)
	if v.Phases, err = h.settled.Phases(ctx, id); err != nil {
		return CandidateView{}, fmt.Errorf("read phases: %w", err)
	}
	review, err := h.settled.ReviewArtifact(ctx, final.ID)
	switch {
	case err == nil:
		v.Review = &review
	case !errors.Is(err, storage.ErrNoReviewArtifact):
		return CandidateView{}, fmt.Errorf("read review artifact: %w", err)
	}
	v.Refusals = refusals(open, run, v.Review)
	switch {
	case v.Decision != nil:
		v.State = StateDecided
	case open:
		v.State = StateRunning
	case run.Verifying():
		v.State = StateJudging // derived at view time, never stored
	case len(v.Refusals) > 0:
		v.State = StateNotApprovable
	default:
		v.State = StateApprovable
	}
	if v.State == StateApprovable {
		v.Binding = &Binding{
			// A verdict is at revision 1, never changed (migration 003's CHECK).
			AttemptID: run.AttemptID, FinalCommit: run.FinalCommit, VerdictRevision: 1,
			EvidenceDigest: run.Judgment.EvidenceDigest, SnapshotDigest: run.Judgment.SnapshotDigest,
			TargetRepository: t.Target.Repository, TargetRef: t.Target.Ref, ExpectedOld: t.BaseCommit,
			ReviewDigest: v.Review.DiffDigest,
		}
	}
	return v, nil
}

// refusals are the reasons the final attempt is not approvable, as the projection shows them.
func refusals(open bool, run RunView, review *storage.StoredReviewArtifact) []string {
	var out []string
	if open {
		out = append(out, "the task has an open attempt: its workflow is not complete")
	}
	if run.Status != "succeeded" {
		out = append(out, "the final attempt did not succeed ("+run.Status+")")
	}
	switch {
	case run.Judgment == nil:
		out = append(out, "the final attempt has no verdict")
	case run.Judgment.Outcome != "pass":
		out = append(out, "the verdict is "+run.Judgment.Outcome+", not pass")
	case run.Judgment.SnapshotDigest == "":
		out = append(out, "the verdict judged no candidate snapshot")
	}
	switch {
	case review == nil:
		out = append(out, "the final attempt has no review")
	case !review.Complete:
		out = append(out, "the review is incomplete: "+review.Reason)
	}
	return out
}

// candidate serves the projection as JSON. It only reads.
func (h *handler) candidate(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	v, err := h.candidateView(r.Context(), r.PathValue("id"))
	switch {
	case errors.Is(err, ErrUnknown):
		refuse(w, http.StatusNotFound, "unknown task")
	case err != nil:
		h.internal(w, "read candidate", err)
	default:
		writeJSON(w, http.StatusOK, candidateJSON(v))
	}
}

func candidateJSON(v CandidateView) map[string]any {
	out := map[string]any{"task_id": v.TaskID, "base_commit": v.BaseCommit, "state": v.State, "refusals": nonNil(v.Refusals),
		"display_state": v.DisplayState(), "rebuilt_as": rebuiltAsJSON(v.RebuiltAs)}
	if v.Target != (storage.Target{}) {
		out["target"] = map[string]string{"repository": v.Target.Repository, "ref": v.Target.Ref, "expected_old": v.BaseCommit}
	}
	if v.Run != nil {
		out["final_attempt"] = settledMap(*v.Run) // console v2 S1d: with its role, runtime, revision, effort and verification
		phases := make([]map[string]any, 0, len(v.Phases))
		for _, p := range v.Phases {
			phases = append(phases, map[string]any{"ordinal": p.Ordinal, "attempt_id": p.AttemptID, "status": p.Status,
				"verdict": p.Verdict, "final_commit": p.FinalCommit, "snapshot_digest": p.SnapshotDigest})
		}
		out["phases"] = phases
	}
	if v.Review != nil {
		review := map[string]any{"complete": v.Review.Complete, "reason": v.Review.Reason, "base_commit": v.Review.BaseCommit,
			"final_commit": v.Review.FinalCommit, "diff_digest": v.Review.DiffDigest, "collected_at": stamp(v.Review.CollectedAt)}
		if v.Review.Complete {
			review["diff_bytes"] = len(v.Review.Diff)
			if utf8.Valid(v.Review.Diff) {
				review["diff"] = string(v.Review.Diff)
			} else {
				review["diff_base64"] = base64.StdEncoding.EncodeToString(v.Review.Diff)
			}
		}
		out["review"] = review
	}
	if v.Binding != nil {
		out["binding"] = *v.Binding
	}
	if v.Provenance != nil {
		out["rebuild"] = provenanceJSON(*v.Provenance)
	}
	if v.Decision != nil {
		decision := decisionJSON(*v.Decision)
		if v.Landing != nil {
			decision["landing"] = landingJSON(*v.Landing)
		}
		out["decision"] = decision
	}
	return out
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// decisionJSON is a settled decision. Its outcome is "approved" or "rejected"; approval alone is
// never "landed": landing is C17, and until it exists the landing is "none".
func decisionJSON(d storage.StoredDecision) map[string]any {
	return map[string]any{
		"id": d.ID, "task_id": d.TaskID, "action": d.Action, "outcome": Outcome(d.Action), "reason": d.Reason,
		"account_id": d.AccountID, "decided_at": stamp(d.DecidedAt), "landing": "none", "authority": authorityJSON(d),
		"binding": Binding{
			AttemptID: d.AttemptID, FinalCommit: d.FinalCommit, VerdictRevision: d.VerdictRevision,
			EvidenceDigest: d.EvidenceDigest, SnapshotDigest: d.SnapshotDigest, TargetRepository: d.Repository,
			TargetRef: d.Ref, ExpectedOld: d.ExpectedOld, ReviewDigest: d.ReviewDigest,
		},
	}
}

// Outcome is a decision action's outcome as the API shows it: "approved" or "rejected". Approval
// alone is never "landed".
func Outcome(action string) string {
	if action == "approve" {
		return "approved"
	}
	return "rejected"
}

// DecisionRequestVersion is the one version of the decision body.
const DecisionRequestVersion = 1

// maxDecisionReason is the reason's limit in bytes, as the table's CHECK.
const maxDecisionReason = 4096

// DecisionRequest is the strict body of POST /api/tasks/{id}/decisions.
type DecisionRequest struct {
	Version int     `json:"version"`
	Action  string  `json:"action"`
	Reason  string  `json:"reason"`
	Binding Binding `json:"binding"`
}

// InvalidDecision is a decision request refused before any write; Reason is safe to show.
type InvalidDecision struct{ Reason string }

func (e *InvalidDecision) Error() string { return e.Reason }

// DecisionRefused is a decision the database refused to bind; Reason is the trigger's reason.
type DecisionRefused struct{ Reason string }

func (e *DecisionRefused) Error() string { return e.Reason }

// DecisionConflict is a request for a task that already has its one decision, whatever the request;
// Original is that decision.
type DecisionConflict struct{ Original storage.StoredDecision }

func (e *DecisionConflict) Error() string { return "the task already has a decision" }

// decide stores the owner's decision. A task that already has one answers 409 with the original
// decision, whatever the request; a decision that does not bind answers 422 with the reason.
func (h *handler) decide(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	id := r.PathValue("id")
	tell(w, did.Refused, did.TaskThing, id)
	if !uuid.MatchString(id) {
		refuse(w, http.StatusNotFound, "unknown task")
		return
	}
	var req DecisionRequest
	if err := decode(r, &req); err != nil {
		refuseBody(w, err, "invalid decision body: "+err.Error())
		return
	}
	var precise []did.Act // the route's act says only that a decision was sent: this says which
	switch req.Action {
	case "approve":
		precise = []did.Act{did.Approved}
	case "reject":
		precise = []did.Act{did.Rejected}
	}
	tell(w, did.Refused, did.TaskThing, id, precise...)
	d, err := h.recordDecision(r.Context(), p, id, req)
	var invalid *InvalidDecision
	var conflict *DecisionConflict
	var refused *DecisionRefused
	var rebuilt *DecisionRebuilt
	switch {
	case errors.As(err, &invalid):
		refuse(w, http.StatusBadRequest, invalid.Reason)
	case errors.As(err, &rebuilt):
		writeJSON(w, http.StatusConflict, map[string]any{"error": rebuilt.Error(), "code": "task-rebuilt", "rebuilt_as": rebuilt.RebuiltAs})
	case errors.As(err, &conflict):
		if conflict.Original.Action == req.Action { // it was so before; who did it first stays the author
			tell(w, did.Already, did.DecisionThing, conflict.Original.ID, precise...)
		}
		writeJSON(w, http.StatusConflict, map[string]any{"error": conflict.Error(), "code": "decision-exists", "decision": decisionJSON(conflict.Original)})
	case errors.As(err, &refused):
		refuse(w, http.StatusUnprocessableEntity, refused.Reason)
	case err != nil:
		tell(w, did.Unknown, did.TaskThing, id, precise...)
		h.internal(w, "decide", err)
	default:
		tell(w, did.Done, did.DecisionThing, d.ID, precise...)
		writeJSON(w, http.StatusCreated, decisionJSON(d))
	}
}

// recordDecision is the decision path of the JSON route and the console: writeDecision as p, with p's
// route (migration 018).
func (h *handler) recordDecision(ctx context.Context, p auth.Principal, id string, req DecisionRequest) (storage.StoredDecision, error) {
	via, kind := authorityOf(p)
	return h.writeDecision(ctx, id, req, storage.Decision{AccountID: p.AccountID, Via: via, TokenKind: kind})
}

// writeDecision is the one decision path, the policy's too: the checks before any write, the one
// writer as by (the account and the route) and the settled read of the result. It returns
// ErrUnknown for a malformed task id, an *InvalidDecision, a *DecisionConflict, a
// *DecisionRefused, or another failure whose text must not be shown.
func (h *handler) writeDecision(ctx context.Context, id string, req DecisionRequest, by storage.Decision) (storage.StoredDecision, error) {
	if !uuid.MatchString(id) {
		return storage.StoredDecision{}, ErrUnknown
	}
	if reason := checkDecision(req); reason != "" {
		return storage.StoredDecision{}, &InvalidDecision{Reason: reason}
	}
	if err := h.notRebuilt(ctx, id); err != nil {
		return storage.StoredDecision{}, err
	}
	b := req.Binding
	stored, err := h.decisions.Write(ctx, storage.Decision{
		TaskID: id, AttemptID: b.AttemptID, FinalCommit: b.FinalCommit, VerdictRevision: b.VerdictRevision,
		EvidenceDigest: b.EvidenceDigest, SnapshotDigest: b.SnapshotDigest, Repository: b.TargetRepository, Ref: b.TargetRef,
		ExpectedOld: b.ExpectedOld, ReviewDigest: b.ReviewDigest, Action: req.Action, Reason: req.Reason,
		AccountID: by.AccountID, Via: by.Via, TokenKind: by.TokenKind, PolicyDigest: by.PolicyDigest,
		Seen: by.Seen,
	})
	switch {
	case errors.Is(err, storage.ErrDecisionExists):
		original, rerr := h.settled.TaskDecision(ctx, id)
		if rerr != nil {
			return storage.StoredDecision{}, fmt.Errorf("read the original decision: %w", rerr)
		}
		return storage.StoredDecision{}, &DecisionConflict{Original: original}
	case errors.Is(err, storage.ErrDecisionRefused):
		return storage.StoredDecision{}, &DecisionRefused{Reason: strings.TrimSpace(strings.TrimPrefix(err.Error(), storage.ErrDecisionRefused.Error()+":"))}
	case err != nil:
		return storage.StoredDecision{}, fmt.Errorf("write decision: %w", err)
	}
	d, err := h.settled.Decision(ctx, stored)
	if err != nil {
		return storage.StoredDecision{}, fmt.Errorf("read the stored decision: %w", err)
	}
	return d, nil
}

// checkDecision refuses, before any write, a body that cannot be a decision.
func checkDecision(req DecisionRequest) string {
	switch {
	case req.Version != DecisionRequestVersion:
		return fmt.Sprintf("unsupported decision version %d, want %d", req.Version, DecisionRequestVersion)
	case req.Action != "approve" && req.Action != "reject":
		return `action must be "approve" or "reject"`
	case len(req.Reason) > maxDecisionReason:
		return fmt.Sprintf("the reason is over %d bytes", maxDecisionReason)
	case strings.ContainsRune(req.Reason, 0):
		return "the reason contains NUL"
	case !uuid.MatchString(req.Binding.AttemptID):
		return "binding.attempt_id is not an attempt id"
	}
	return ""
}

// decision serves one settled decision.
func (h *handler) decision(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	id := r.PathValue("id")
	if !uuid.MatchString(id) {
		refuse(w, http.StatusNotFound, "unknown decision")
		return
	}
	d, err := h.settled.Decision(r.Context(), id)
	switch {
	case errors.Is(err, storage.ErrNoDecision):
		refuse(w, http.StatusNotFound, "unknown decision")
	case err != nil:
		h.internal(w, "read decision", err)
	default:
		out := decisionJSON(d)
		res, err := h.settled.LandingResult(r.Context(), id)
		switch {
		case err == nil:
			out["landing"] = landingJSON(res)
		case !errors.Is(err, storage.ErrNoLandingResult):
			h.internal(w, "read landing result", err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	}
}
