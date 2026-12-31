package api

import (
	"net/http"
	"strconv"

	"underswell/internal/auth"
	"underswell/internal/storage"
)

// GET /api/model-assignment/revisions, the stored revisions newest first, one page at a time. The cursor is a revision
// id: a page holds the revisions below it; next_before is the cursor of the next page, null on the last one. It writes
// nothing.

// Revision page bounds: the default page and the largest a request may ask for.
const (
	revisionPage    = 20
	revisionPageMax = 50
)

// pageQuery reads before (0 when absent) and limit (revisionPage when absent) from the query; false for a value that
// is not a number in range.
func pageQuery(r *http.Request) (before int64, limit int, ok bool) {
	before, limit = 0, revisionPage
	if s := r.URL.Query().Get("before"); s != "" {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil || n < 1 {
			return 0, 0, false
		}
		before = n
	}
	if s := r.URL.Query().Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > revisionPageMax {
			return 0, 0, false
		}
		limit = n
	}
	return before, limit, true
}

func (h *readsHandler) revisions(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	before, limit, ok := pageQuery(r)
	if !ok {
		refuse(w, http.StatusBadRequest, "before must be a revision id and limit 1 to 50")
		return
	}
	if h.revs == nil {
		unavailable(w)
		return
	}
	list := []revisionRow{}
	err := h.revs.AssignmentRevisions(r.Context(), before, limit+1, func(a storage.StoredAssignment, prev int64, account string) {
		list = append(list, revisionRow{a, prev, account})
	})
	if err != nil {
		h.internal(w, "read the model assignment revisions", err)
		return
	}
	writeJSON(w, http.StatusOK, revisionsJSON(list, limit))
}

// revisionRow is one revision: its stored assignment, its previous revision (0 for none) and its author.
type revisionRow struct {
	storage.StoredAssignment
	PrevID    int64
	AccountID string
}

// revisionsJSON is the first limit revisions of list and the next page's cursor, when list holds one more.
func revisionsJSON(list []revisionRow, limit int) map[string]any {
	var next any
	if len(list) > limit {
		list, next = list[:limit], list[limit-1].ID
	}
	out := []map[string]any{}
	for _, v := range list {
		entries := []map[string]string{}
		for _, e := range v.Entries {
			entries = append(entries, map[string]string{"runtime": e.Runtime, "product": e.Product, "role": e.Role, "model": e.Model, "effort": e.Effort})
		}
		var prev any
		if v.PrevID != 0 {
			prev = v.PrevID
		}
		out = append(out, map[string]any{"id": v.ID, "prev_id": prev, "digest": v.Digest, "account_id": v.AccountID, "via": "session",
			"reason": v.Reason, "stored_at": stamp(v.StoredAt), "entries": entries})
	}
	return map[string]any{"revisions": out, "next_before": next}
}
