package authweb

// People (users design v3, sections 1, 2 and 4E): who can enter, and removing a person. Every change writes its own
// line of who did what in its transaction, so its route is ByWork and a refusal leaves no line.

import (
	"errors"
	"net/http"
	"regexp"
	"time"

	"underswell/internal/auth"
	"underswell/internal/authstate"
)

// rowID is the form of an account's or an invitation's id, asked before the database.
var rowID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func peopleRoutes(h *handler) []Route {
	return []Route{
		{Method: http.MethodGet, Path: "/auth/people", Auth: BrowserSession, Handle: h.people},
		{Method: http.MethodPost, Path: "/auth/people/{id}/remove", Auth: BrowserSession, ByWork: true, Handle: h.removePerson},
	}
}

// refusals are the sentences for the person of what the parts below refuse.
var refusals = []struct {
	err    error
	status int
	text   string
}{
	{auth.ErrUnauthenticated, http.StatusUnauthorized, "not authenticated"},
	{authstate.ErrMailChanged, http.StatusConflict, "somebody changed the mail settings, look again"},
	{authstate.ErrMailPairNeeded, http.StatusConflict, "make a new key pair and register it at Microsoft"},
	{authstate.ErrMailSecretNeeded, http.StatusConflict, "type the password or token again"},
	{authstate.ErrMailSecretIsUser, http.StatusBadRequest, "the secret is the same as the user name; for Postmark, choose Postmark"},
	{authstate.ErrNoMail, http.StatusConflict, "no mail settings are saved"},
	{authstate.ErrMailTooMany, http.StatusTooManyRequests, "too many test messages; wait an hour"},
	{authstate.ErrMailInput, http.StatusBadRequest, "these mail settings do not fit together"},
	{auth.ErrNeedsSession, http.StatusUnauthorized, "this needs a browser session"},
	{auth.ErrRateLimited, http.StatusTooManyRequests, "too many sign-in attempts; wait 5 minutes"},
	{auth.ErrUsernameRule, http.StatusBadRequest, auth.ErrUsernameRule.Error()},
	{auth.ErrPasswordRule, http.StatusBadRequest, auth.ErrPasswordRule.Error()},
	{auth.ErrEmail, http.StatusBadRequest, "this is not one e-mail address"},
	{authstate.ErrNameTaken, http.StatusConflict, "this name is taken"},
	{authstate.ErrAddressTaken, http.StatusConflict, "this address is taken"},
	{authstate.ErrNoLink, http.StatusConflict, "this invitation or link no longer works"},
	{authstate.ErrNoAccount, http.StatusNotFound, "no such person"},
	{authstate.ErrOneself, http.StatusConflict, "you cannot do this to yourself"},
	{authstate.ErrFirstAccountStays, http.StatusConflict, "the first account cannot be removed"},
	{authstate.ErrNoSession, http.StatusUnauthorized, "not authenticated"},
	{authstate.ErrAccountChanged, http.StatusConflict, "your account changed meanwhile, try again"},
	{authstate.ErrFirstAccountLink, http.StatusConflict, "another person cannot make a password link for the first account: it is made on the machine with underswell password-link, or by \"I forgot\" when its address is confirmed"},
}

// peopleFail answers a refusal with its sentence. Anything else is logged by the class of its cause only: an error of
// these routes may hold a name, an address or a row (users design v3, section 2).
func (h *handler) peopleFail(w http.ResponseWriter, r *http.Request, err error, status int, text string) {
	for _, known := range refusals {
		if errors.Is(err, known.err) {
			refuse(w, known.status, known.text)
			return
		}
	}
	h.log.Error("people internal error", "path", r.Pattern, "class", authstate.ErrClass(err))
	refuse(w, status, text)
}

func (h *handler) failed(w http.ResponseWriter, r *http.Request, err error) {
	h.peopleFail(w, r, err, http.StatusInternalServerError, "internal error")
}

func instant(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func (h *handler) people(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	members, waiting, err := h.svc.People(r.Context(), p)
	if err != nil {
		h.failed(w, r, err)
		return
	}
	people := make([]map[string]any, len(members))
	for i, m := range members {
		people[i] = map[string]any{"id": m.ID, "username": m.Username, "email": m.Email, "email_confirmed": m.Confirmed,
			"first": m.First, "you": m.ID == p.AccountID}
		if !m.LastSeen.IsZero() {
			people[i]["last_seen"] = instant(m.LastSeen)
		}
	}
	invitations := make([]map[string]any, len(waiting))
	for i, v := range waiting {
		invitations[i] = map[string]any{"id": v.ID, "username": v.Username, "email": v.Email, "expires_at": instant(v.Expires)}
		if v.Mail != "" {
			invitations[i]["mail"] = v.Mail
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"people": people, "invitations": invitations})
}

func (h *handler) removePerson(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	id := r.PathValue("id")
	if !rowID.MatchString(id) {
		refuse(w, http.StatusNotFound, "no such person")
		return
	}
	if err := decodeObject(r, &struct{}{}); err != nil {
		refuse(w, http.StatusBadRequest, "body must be {}")
		return
	}
	if err := h.svc.Remove(r.Context(), p, id); err != nil {
		h.failed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
