package api

import (
	"errors"
	"net/http"
	"underswell/internal/did"

	"underswell/internal/auth"
	"underswell/internal/pkgsource"
)

// sourceBody is the body of an add (revision 0) or of a set (the revision it replaces).
type sourceBody struct {
	revision int64
	src      pkgsource.Source
}

func readSource(r *http.Request) (sourceBody, error) {
	var q sourceBody
	s := &q.src
	return q, decodeFields(r, map[string]any{"revision": &q.revision, "name": &s.Name, "kind": &s.Kind, "url": &s.URL,
		"mode": &s.Mode, "patterns": &s.Patterns, "projects": &s.Projects, "ca": &s.CA, "private_address": &s.PrivateAddress,
		"ip_literal": &s.IPLiteral, "enabled": &s.Enabled})
}

func (h *sourcesHandler) list(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	all, err := h.svc.List(r.Context())
	if err != nil {
		h.internal(w, "list package sources", err)
		return
	}
	views := make([]map[string]any, 0, len(all))
	for _, s := range all {
		views = append(views, sourceView(s))
	}
	writeJSON(w, http.StatusOK, map[string]any{"sources": views})
}

func (h *sourcesHandler) add(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	q, err := readSource(r)
	if err != nil || q.revision != 0 {
		refuse(w, http.StatusBadRequest, "the body is not a package source without a revision")
		return
	}
	if h.checked(w, q.src.Check()) {
		got, err := h.svc.Add(r.Context(), q.src, actorOf(p))
		h.answer(w, "add a package source", http.StatusCreated, got, err)
	}
}

func (h *sourcesHandler) set(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	q, err := readSource(r)
	if err != nil || q.revision < 1 || !uuid.MatchString(r.PathValue("id")) {
		refuse(w, http.StatusBadRequest, "the body is not a package source with the revision it replaces")
		return
	}
	if h.checked(w, q.src.Check()) {
		got, err := h.svc.Set(r.Context(), r.PathValue("id"), q.revision, q.src, actorOf(p))
		h.answer(w, "set a package source", http.StatusOK, got, err)
	}
}

func (h *sourcesHandler) remove(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	var revision int64
	if err := decodeFields(r, map[string]any{"revision": &revision}); err != nil || revision < 1 || !uuid.MatchString(r.PathValue("id")) {
		refuse(w, http.StatusBadRequest, "the body is not the revision the removal ends")
		return
	}
	got, err := h.svc.Remove(r.Context(), r.PathValue("id"), revision, actorOf(p))
	if errors.Is(err, pkgsource.ErrNoSource) {
		tell(w, did.Already, "", "") // it is not there: nothing was refused
	}
	h.answer(w, "remove a package source", http.StatusOK, got, err)
}
