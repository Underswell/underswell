package api

import (
	"errors"
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/storage"
)

func proofJSON(p storage.ModelProof) map[string]any {
	return map[string]any{"id": p.ID, "runtime": p.Runtime, "name": p.Name, "effort": p.Effort, "result": p.Result, "words": p.Words}
}

func modelJSON(m storage.ModelRow) map[string]any {
	return map[string]any{"runtime": m.Runtime, "name": m.Name, "nickname": m.Nickname, "origin": m.Origin, "trains": m.Trains}
}

// listModels answers the live rows with their last proofs, and the proof under way.
func (h *modelHandler) listModels(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	rows, err := h.reads.ModelRows(r.Context())
	if err != nil {
		h.internal(w, "read the list of models", err)
		return
	}
	can, err := h.reads.ChoosableModels(r.Context())
	if err != nil {
		h.internal(w, "read the models that can be chosen", err)
		return
	}
	past, err := h.reads.ModelProofs(r.Context())
	if err != nil {
		h.internal(w, "read the proofs", err)
		return
	}
	choosable, proofs := map[string]bool{}, map[string][]map[string]any{}
	for _, m := range can {
		choosable[m.Name] = true
	}
	var proving any
	for _, p := range past {
		if p.Result == "" {
			proving = map[string]any{"id": p.ID, "runtime": p.Runtime, "name": p.Name, "effort": p.Effort, "at": stamp(p.At)}
			continue
		}
		proofs[p.Name] = append(proofs[p.Name], map[string]any{"id": p.ID, "effort": p.Effort, "result": p.Result, "words": p.Words, "at": stamp(p.At)})
	}
	list := []map[string]any{}
	for _, m := range rows {
		row := modelJSON(m)
		row["choosable"], row["unit"] = choosable[m.Name], m.Name == h.Unit
		row["proofs"] = append([]map[string]any{}, proofs[m.Name]...)
		list = append(list, row)
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": list, "proving": proving, "can_prove": h.Prover != nil})
}

// proof answers one proof: result "" while it is under way.
func (h *modelHandler) proof(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	id := r.PathValue("id")
	p, err := storage.ModelProof{}, storage.ErrUnknown
	if uuid.MatchString(id) {
		p, err = h.writes.Proof(r.Context(), id)
	}
	switch {
	case errors.Is(err, storage.ErrUnknown):
		refuse(w, http.StatusNotFound, "there is no such proof")
	case err != nil:
		h.internal(w, "read the proof", err)
	default:
		writeJSON(w, http.StatusOK, proofJSON(p))
	}
}
