package api

// Who did what (users design v3, section 6): GET /api/history and GET /api/people, for a signed-in person's browser
// session or her own bearer token, never the limited agent token. The words typed travel in the query and the log has
// the path only; nothing of them is stored.

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"underswell/internal/auth"
	"underswell/internal/authstate"
	"underswell/internal/authweb"
	"underswell/internal/did"
	"underswell/internal/storage"
)

// HistoryPath and PeoplePath are the two reads.
const (
	HistoryPath = "/api/history"
	PeoplePath  = "/api/people"
)

const (
	historyWords     = 5
	historyWordBytes = 64
)

// HistoryStore is the reading the routes need; *storage.AuthStore is one.
type HistoryStore interface {
	History(ctx context.Context, q storage.HistoryQuery) (storage.HistoryPage, error)
	People(ctx context.Context) ([]storage.Person, error)
}

// HistoryRoutes are the two reads, which the server adds to the table.
func HistoryRoutes(store HistoryStore, log *slog.Logger) []authweb.Route {
	return historyRoutes(&historyHandler{handler: &handler{log: log}, store: store})
}

func historyRoutes(h *historyHandler) []authweb.Route {
	return []authweb.Route{
		{Method: http.MethodGet, Path: HistoryPath, Auth: authweb.SessionOrBearer, Handle: h.history},
		{Method: http.MethodGet, Path: PeoplePath, Auth: authweb.SessionOrBearer, Handle: h.people},
	}
}

var uuidWord = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type historyHandler struct {
	*handler
	store HistoryStore
}

type historyPerson struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name,omitempty"`
}

type historyWho struct {
	Way string `json:"way"`
	historyPerson
}

type historyThing struct {
	Kind   string `json:"kind,omitempty"`
	ID     string `json:"id,omitempty"`
	Name   string `json:"name,omitempty"`
	Title  string `json:"title,omitempty"`
	Reason string `json:"reason,omitempty"`
	TaskID string `json:"task_id,omitempty"` // a decision's task, for a link
}

type historyLine struct {
	At      time.Time      `json:"at"`
	Who     historyWho     `json:"who"`
	Act     string         `json:"act"`
	Did     string         `json:"did,omitempty"`
	Outcome string         `json:"outcome"`
	Mail    string         `json:"mail,omitempty"`
	Subject *historyPerson `json:"subject,omitempty"`
	Thing   *historyThing  `json:"thing,omitempty"`
	About   string         `json:"about,omitempty"`
}

func historyLineJSON(l storage.HistoryLine) historyLine {
	out := historyLine{At: l.At.UTC(), Who: historyWho{l.Via, historyPerson{l.ActorID, l.ActorName}}, Act: l.Act, Did: l.Did,
		Outcome: l.Outcome, Mail: l.Mail, About: l.About}
	if l.SubjectID != "" {
		out.Subject = &historyPerson{l.SubjectID, l.SubjectName}
	}
	if thing := (historyThing{l.ThingKind, l.ThingID, l.Thing, l.Title, l.Reason, l.TaskID}); thing != (historyThing{}) {
		out.Thing = &thing
	}
	return out
}

func (h *historyHandler) history(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	q, bad := historyQuery(r.URL.RawQuery)
	if bad != "" {
		refuse(w, http.StatusBadRequest, bad)
		return
	}
	if h.store == nil {
		unavailable(w)
		return
	}
	page, err := h.store.History(r.Context(), q)
	switch {
	case errors.Is(err, storage.ErrHistoryTooMany):
		refuse(w, http.StatusServiceUnavailable, "too_many")
		return
	case err != nil:
		h.unread(w, "read who did what", err)
		return
	}
	lines := make([]historyLine, len(page.Lines))
	for i, l := range page.Lines {
		lines[i] = historyLineJSON(l)
	}
	writeJSON(w, http.StatusOK, map[string]any{"lines": lines, "total": page.Total, "more": page.More, "page": q.Page,
		"upto": uptoWord(page.Upto)})
}

func (h *historyHandler) people(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	if h.store == nil {
		unavailable(w)
		return
	}
	people, err := h.store.People(r.Context())
	if err != nil {
		h.unread(w, "read the people", err)
		return
	}
	out := make([]historyPerson, len(people))
	for i, p := range people {
		out[i] = historyPerson{p.ID, p.Name}
	}
	writeJSON(w, http.StatusOK, map[string]any{"people": out})
}

// unread is internal for a reading whose error may hold a name or a row: only its class is logged.
func (h *historyHandler) unread(w http.ResponseWriter, what string, err error) {
	h.log.Error("api internal error", "what", what, "class", authstate.ErrClass(err))
	authweb.Lost(w)
	refuse(w, http.StatusInternalServerError, "internal error")
}

// historyQuery reads the query, or says which rule it breaks.
func historyQuery(raw string) (storage.HistoryQuery, string) {
	q := storage.HistoryQuery{Page: 1}
	v, err := url.ParseQuery(raw)
	if err != nil {
		return q, "the query is not well written"
	}
	for _, one := range []string{"from", "to", "who", "page", "upto"} {
		if len(v[one]) > 1 {
			return q, one + " is said at most once"
		}
	}
	from, err := time.Parse(time.RFC3339, v.Get("from"))
	if err != nil {
		return q, "from must be an instant: a range of days is needed"
	}
	to, err := time.Parse(time.RFC3339, v.Get("to"))
	if err != nil {
		return q, "to must be an instant: a range of days is needed"
	}
	q.From, q.To = &from, &to
	if !from.Before(to) {
		return q, "from must be before to"
	}
	switch who := v.Get("who"); {
	case who == "":
	case who == "bosun":
		q.Who.Bosun = true
	case who == "machine":
		q.Who.Machine = true
	case uuidWord.MatchString(who):
		q.Who.ActorID = who
	default:
		return q, "who must be a person's id, bosun or machine"
	}
	words, acts := v["word"], v["acts"]
	if len(words) > historyWords || len(words) != len(acts) {
		return q, "at most 5 words, each with its acts"
	}
	for i, text := range words {
		if strings.TrimSpace(text) == "" || len(text) > historyWordBytes || !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
			return q, "a word must be text of at most 64 bytes"
		}
		word := storage.HistoryWord{Text: text}
		if acts[i] != "" {
			word.Acts = strings.Split(acts[i], ",")
		}
		for _, a := range word.Acts {
			if !slices.Contains(did.Acts(), did.Act(a)) {
				return q, "acts must be codes of the closed list"
			}
		}
		q.Words = append(q.Words, word)
	}
	if page := v.Get("page"); page != "" {
		last := storage.HistoryMost / storage.HistoryLines
		if q.Page, err = strconv.Atoi(page); err != nil || q.Page < 1 || q.Page > last {
			return q, fmt.Sprintf("page must be from 1 to %d", last)
		}
	}
	if word := v.Get("upto"); word != "" {
		var ok bool
		if q.Upto, ok = uptoOf(word); !ok {
			return q, "upto is not one this list gave"
		}
	} else if q.Page > 1 {
		return q, "a page after the first needs the first one's upto"
	}
	return q, ""
}

// uptoWord is the first page's instant, as one opaque word.
func uptoWord(u storage.HistoryUpto) string {
	return base64.RawURLEncoding.EncodeToString(strconv.AppendInt(nil, u.At.UnixMicro(), 10))
}

func uptoOf(word string) (storage.HistoryUpto, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(word)
	if err != nil {
		return storage.HistoryUpto{}, false
	}
	n, err := strconv.ParseInt(string(raw), 10, 64)
	if err != nil || n <= 0 {
		return storage.HistoryUpto{}, false
	}
	return storage.HistoryUpto{At: time.UnixMicro(n).UTC()}, true
}
