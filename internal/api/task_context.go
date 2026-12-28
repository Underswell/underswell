package api

import (
	"net/http"

	"underswell/internal/auth"
)

// taskContext projects the project configuration and the console's default base. Console v2 S1c: it also shows
// the target ref, the engine's slots, the runtimes, and each product of the set.
func (h *handler) taskContext(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	console := Console{h: h}
	base, err := console.emptyBase(r.Context())
	if err != nil {
		h.internal(w, "read task context base", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"project": h.project.Name, "base_commit_default": base, "from_volume": h.project.FromVolume,
		"target_ref": h.inst.TargetRef, "slots": h.inst.slots(), "runtimes": nonNil(h.runtimes), "products": h.productList(),
	})
}

// productList is one entry per product of the set, in its order: the name, the model assignment key, the kind (one-step
// or workflow), the image profile (empty: the production image), and whether this server runs it, by the create's
// image check, with the check's reason when it does not.
func (h *handler) productList() []map[string]any {
	out := []map[string]any{}
	for _, p := range h.inst.Products {
		kind, reason := "workflow", ""
		if len(p.Workflow) == 1 {
			kind = "one-step"
		}
		if h.inst.Runnable != nil {
			if err := h.inst.Runnable(p); err != nil {
				reason = err.Error()
			}
		}
		out = append(out, map[string]any{"name": p.Name, "key": p.Key, "kind": kind, "image_profile": p.ImageProfile,
			"runnable": reason == "", "reason": reason})
	}
	return out
}
