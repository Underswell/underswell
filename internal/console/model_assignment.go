package console

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"underswell/internal/api"
	"underswell/internal/auth"
	"underswell/internal/did"
	"underswell/internal/models"
)

// The model assignment on today's console. The page shows the current entries and digest; a
// signed-in person's session also gets a form, one select per key offering the runtimes' options,
// that posts with the session's CSRF header to the console's route, which stores through the API's
// one store.

// assignmentSelect is one key's select: its field, its label and its options.
type assignmentSelect struct {
	Field, Label string
	Options      []assignmentOption
}

type assignmentOption struct {
	Value, Label string
	Selected     bool
}

type assignmentData struct {
	page
	View    api.AssignmentView
	May     bool
	Selects []assignmentSelect
}

// fieldOf is a key's form field.
func fieldOf(k models.Key) string { return "entry:" + k.Product + "/" + k.Role }

// optionsOf are an entry's choices on the runtimes: codex, each proposed model at medium and at high;
// claude, each allowed model with no effort, labelled so (the CLI's own default, never the Planner's
// high by mistake), then at each measured effort; opencode, each model of its ladder with no effort,
// which it does not take (answer 1024).
func optionsOf(runtimes []string) []assignmentOption {
	var out []assignmentOption
	add := func(v, label string) { out = append(out, assignmentOption{Value: v, Label: v + label}) }
	for _, rt := range runtimes {
		switch rt {
		case "codex":
			for _, m := range models.CodexProposed() {
				add(rt+" "+m+" medium", "")
				add(rt+" "+m+" high", "")
			}
		case "opencode":
			for _, m := range models.OpenCodeLadder() {
				add(rt+" "+m, "")
			}
		case "claude":
			for _, m := range models.Allowed() {
				add(rt+" "+m, " (no --effort: the CLI's own default)")
				for _, e := range models.ClaudeEfforts() {
					add(rt+" "+m+" "+e, "")
				}
			}
		}
	}
	return out
}

func (h *handler) assignmentPage(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	v, err := h.runs.Assignment(r.Context())
	if err != nil {
		h.internal(w, "read the model assignment", err)
		return
	}
	data := assignmentData{page: newPage(p), View: v, May: api.AuthorizeAssignment(p) == nil}
	for _, k := range v.Keys {
		current := ""
		for _, e := range v.Entries {
			if e.Product == k.Product && e.Role == k.Role {
				current = strings.TrimSpace(e.Runtime + " " + e.Model + " " + e.Effort)
			}
		}
		s := assignmentSelect{Field: fieldOf(k), Label: k.Product + " / " + k.Role}
		listed := false
		for _, o := range optionsOf(v.Runtimes) {
			o.Selected = o.Value == current
			listed = listed || o.Selected
			s.Options = append(s.Options, o)
		}
		if !listed && strings.HasPrefix(current, "opencode ") { // or a sent form would replace it
			s.Options = append(s.Options, assignmentOption{Value: current, Label: current, Selected: true})
		}
		data.Selects = append(data.Selects, s)
	}
	h.render(w, http.StatusOK, "model-assignment", data)
}

// storeAssignment refuses any other principal before any read, then stores through the API's one store.
func (h *handler) storeAssignment(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	say(w, did.Refused, "", "")
	var refusal *api.AssignmentRefusal
	if err := api.AuthorizeAssignment(p); errors.As(err, &refusal) {
		h.message(w, refusal.Status, refusal.Reason)
		return
	}
	v, err := h.runs.Assignment(r.Context())
	if err != nil {
		h.internal(w, "read the model assignment", err)
		return
	}
	names := []string{"prev_id", "reason"}
	for _, k := range v.Keys {
		names = append(names, fieldOf(k))
	}
	fields, ok := h.form(w, r, names...)
	if !ok {
		return
	}
	req := api.AssignmentRequest{Reason: fields["reason"]}
	req.PrevID, err = strconv.ParseInt(fields["prev_id"], 10, 64)
	for _, k := range v.Keys {
		parts := strings.Split(fields[fieldOf(k)], " ")
		if len(parts) < 2 || len(parts) > 3 {
			err = errors.Join(err, errors.New("not an option"))
			continue
		}
		e := models.Entry{Runtime: parts[0], Product: k.Product, Role: k.Role, Model: parts[1]}
		if len(parts) == 3 {
			e.Effort = parts[2]
		}
		req.Entries = append(req.Entries, e)
	}
	if err != nil {
		h.message(w, http.StatusBadRequest, "The form is not the one this page sends.")
		return
	}
	_, err = h.runs.StoreAssignment(r.Context(), p, req)
	switch {
	case errors.As(err, &refusal):
		if refusal.Already {
			say(w, did.Already, "", "")
		}
		h.message(w, refusal.Status, refusal.Reason)
	case err != nil:
		h.internal(w, "store the model assignment", err)
	default:
		say(w, did.Done, "", "")
		w.Header().Set("HX-Redirect", AssignmentPath)
		w.WriteHeader(http.StatusNoContent)
	}
}
