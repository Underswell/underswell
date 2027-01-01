package authweb

// Mail (users design v3, section 7): how Underswell sends it. Any signed-in person reads and changes it; a change asks
// her own password, and the secret is never answered.

import (
	"context"
	"errors"
	"net/http"
	"time"

	"underswell/internal/auth"
	"underswell/internal/authstate"
	"underswell/internal/mailer"
)

// Mail is how mail is set up.
type Mail interface {
	// Choices are the kinds of sending the program has; the page shows only those.
	Choices() []string
	// View is the settings and the certificates, of one moment.
	View(ctx context.Context) (mailer.View, error)
	Save(ctx context.Context, actorID string, in authstate.MailSave) (int, error)
	Remove(ctx context.Context, actorID string, seen int, pair string) (int, error)
	// Test sends the test message with the saved settings, or with those given.
	Test(ctx context.Context, actorID, to string, unsaved *authstate.MailSave) (mailer.Outcome, error)
	// Ready says whether mail is set up.
	Ready(ctx context.Context) (bool, error)
	// SendInvitation queues the mail of an invitation's link and says whether it was taken.
	SendInvitation(linkID, to, by, key string) bool
	// SendPassword queues the mail of the link of a forgotten password.
	SendPassword(linkID, to, key string)
	// SendConfirmation queues the mail that confirms an address, to that address; false when it is not sent.
	SendConfirmation(linkID, to, key string) bool
	// TellFormerAddress tells a confirmed address that it is no longer the one of that person.
	TellFormerAddress(to, username string)
	// Former is how mail is sent now, nil when not set up; TellMailChanged tells of a change with it.
	Former(ctx context.Context) (*mailer.Former, error)
	TellMailChanged(former *mailer.Former, to []string, by string)
	// Later runs a job in the background; when too many wait it is not run, and nothing is said.
	Later(job func(context.Context))
	MailPairs
}

// mailReady says whether a link can be mailed, within mailWait. An error is not "no mail": it is not known, and it is
// logged here.
func (h *handler) mailReady(ctx context.Context) (bool, error) {
	if h.mail == nil {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(ctx, mailWait)
	defer cancel()
	ready, err := h.mail.Ready(ctx)
	if err != nil {
		h.log.Error("mail internal error", "class", authstate.ErrClass(err))
	}
	return ready, err
}

// unopened is the true cause where a link would be mailed and no page opens it.
const unopened = "mail is set up, but the console that is served has no page that opens a mailed link, so no link was made: " +
	"place a console with underswell console DIR sha256:DIGEST, then run underswell down and underswell up"

// noPage says that mail is set up and no page opens a mailed link: no link is then made for the mail, and none that
// is there is made void. A desk that cannot say has its pages.
func (h *handler) noPage(ready bool) bool {
	m, ok := h.mail.(interface{ Opens() bool })
	return ready && ok && !m.Opens()
}

// mailForLink is mailReady where a link is made all the same: a link works without mail.
func (h *handler) mailForLink(ctx context.Context) bool {
	ready, _ := h.mailReady(ctx)
	return ready
}

func mailRoutes(h *handler) []Route {
	return []Route{
		{Method: http.MethodGet, Path: "/auth/mail", Auth: BrowserSession, Handle: h.withMail(h.mailSettings)},
		{Method: http.MethodPost, Path: "/auth/mail", Auth: BrowserSession, ByWork: true, Handle: h.withMail(h.saveMail)},
		{Method: http.MethodPost, Path: "/auth/mail/remove", Auth: BrowserSession, ByWork: true, Handle: h.withMail(h.removeMail)},
		{Method: http.MethodPost, Path: "/auth/mail/test", Auth: BrowserSession, ByWork: true, Handle: h.withMail(h.testMail)},
		{Method: http.MethodPost, Path: "/auth/mail/pair", Auth: BrowserSession, ByWork: true, Handle: h.withMail(h.newMailPair)},
		{Method: http.MethodGet, Path: "/auth/mail/certificate", Auth: BrowserSession, Handle: h.withMail(h.mailCertificate)},
	}
}

func (h *handler) withMail(next func(http.ResponseWriter, *http.Request, auth.Principal)) func(http.ResponseWriter, *http.Request, auth.Principal) {
	return func(w http.ResponseWriter, r *http.Request, p auth.Principal) {
		if h.mail == nil {
			refuse(w, http.StatusServiceUnavailable, "this server sends no mail")
			return
		}
		next(w, r, p)
	}
}

func (h *handler) mailSettings(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	ctx, cancel := context.WithTimeout(r.Context(), mailWait)
	defer cancel()
	view, err := h.mail.View(ctx)
	if err != nil {
		h.failed(w, r, err)
		return
	}
	set := view.Settings
	answer := map[string]any{"choices": h.mail.Choices(), "revision": set.Revision, "secret_set": set.SecretSet}
	answer["ses_regions"] = authstate.SESRegions
	addCertificates(answer, view)
	if set.Kind != "" {
		answer["kind"], answer["fields"], answer["from"], answer["changed_at"] = set.Kind, set.Fields, set.From, instant(set.ChangedAt)
		answer["changed_by"], answer["last_test"] = set.ChangedByName, lastTest(set.LastTest)
	}
	writeJSON(w, http.StatusOK, answer)
}

// lastTest is the last test as a test is answered, with when; nil when there is none.
func lastTest(t *authstate.MailTest) any {
	if t == nil {
		return nil
	}
	end, step, code := mailer.Told(t.Outcome, t.About)
	return map[string]any{"at": instant(t.At), "end": end, "step": step, "code": code}
}

func (h *handler) removeMail(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	var body struct {
		Password string `json:"password"`
		Revision *int   `json:"revision"`
		Pair     string `json:"pair"`
		PairOnly bool   `json:"pair_only"`
	}
	if err := decodeExact(r, &body, []string{"password"}, "revision", "pair", "pair_only"); err != nil || !body.PairOnly && body.Revision == nil {
		refuse(w, http.StatusBadRequest, "body must be {password, revision, pair, pair_only}")
		return
	}
	if !h.reentered(w, r, p, body.Password) {
		return
	}
	var revision int
	var err error
	if body.PairOnly {
		// the waiting pair alone: the settings in use stay, and nobody is told of a change
		revision, err = h.mail.DropPair(r.Context(), p.AccountID, body.Pair)
	} else {
		former := h.formerMail(r.Context())
		if revision, err = h.mail.Remove(r.Context(), p.AccountID, *body.Revision, body.Pair); err == nil {
			h.tellMailChanged(r.Context(), p, former)
		}
	}
	if err != nil {
		h.failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"revision": revision})
}

// formerMail is the sending before a change. What fails is only logged: the change is not held, and its act tells it.
func (h *handler) formerMail(ctx context.Context) *mailer.Former {
	ctx, cancel := context.WithTimeout(ctx, mailWait)
	defer cancel()
	former, err := h.mail.Former(ctx)
	if err != nil {
		h.log.Error("mail internal error", "class", authstate.ErrClass(err))
	}
	return former
}

// tellMailChanged tells every other person with a confirmed address, with the former sending, when there was one.
func (h *handler) tellMailChanged(ctx context.Context, p auth.Principal, former *mailer.Former) {
	if former == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), mailWait)
	defer cancel()
	to, err := h.svc.OthersConfirmed(ctx, p)
	if err != nil {
		h.log.Error("mail internal error", "class", authstate.ErrClass(err))
		return
	}
	h.mail.TellMailChanged(former, to, p.Username)
}

// mailBody is the settings as the page sends them; no secret keeps the stored one.
type mailBody struct {
	Kind   string            `json:"kind"`
	Fields map[string]string `json:"fields"`
	From   string            `json:"from"`
	Secret *string           `json:"secret"`
}

func (b mailBody) save(seen int) authstate.MailSave {
	in := authstate.MailSave{Seen: seen, Kind: b.Kind, Fields: b.Fields, From: b.From}
	if b.Secret != nil {
		in.Secret = []byte(*b.Secret)
	}
	return in
}

func (h *handler) saveMail(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	var body struct {
		mailBody
		Password string `json:"password"`
		Revision int    `json:"revision"`
		Pair     string `json:"pair"`
	}
	if err := decodeExact(r, &body, []string{"password", "revision", "kind", "fields", "from"}, "secret", "pair"); err != nil {
		refuse(w, http.StatusBadRequest, "body must be {password, revision, pair, kind, fields, from, secret}")
		return
	}
	if !h.reentered(w, r, p, body.Password) {
		return
	}
	in := body.save(body.Revision)
	in.Pair = body.Pair
	former := h.formerMail(r.Context())
	revision, err := h.mail.Save(r.Context(), p.AccountID, in)
	if err != nil {
		h.failed(w, r, err)
		return
	}
	h.tellMailChanged(r.Context(), p, former)
	writeJSON(w, http.StatusOK, map[string]int{"revision": revision})
}

// testMail sends the test message and answers how it ended: a step of our list and at most the server's number.
// {to} alone uses the saved settings; else all the settings but the secret are given.
func (h *handler) testMail(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	var body struct {
		mailBody
		To string `json:"to"`
	}
	typed, err := testForm(r)
	if err == nil {
		err = decodeObject(r, &body)
	}
	if err != nil {
		refuse(w, http.StatusBadRequest, "body must be {to} or {to, kind, fields, from, secret}")
		return
	}
	var unsaved *authstate.MailSave
	if typed {
		in := body.save(0)
		unsaved = &in
	}
	o, err := h.mail.Test(r.Context(), p.AccountID, body.To, unsaved)
	if err != nil {
		h.failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"end": o.End, "step": o.Step, "code": o.Code})
}

// testForm says which of the two bodies of a test this is, and that it is exactly one of them: {to}, or to, kind,
// fields and from, with or without secret, none null. The body is left to be read again.
func testForm(r *http.Request) (typed bool, err error) {
	members, err := bodyMembers(r)
	if err != nil {
		return false, err
	}
	n := 0
	for name, value := range members {
		if string(value) == "null" {
			return false, errors.New("a null member")
		}
		switch name {
		case "kind", "fields", "from":
			n++
		case "secret":
		case "to":
		default:
			return false, errors.New("an unknown member")
		}
	}
	_, to := members["to"]
	_, secret := members["secret"]
	if !to || n != 0 && n != 3 || n == 0 && secret {
		return false, errors.New("neither form")
	}
	return n == 3, nil
}

// mailWait bounds a read or a password check of the mail's routes.
const mailWait = 15 * time.Second
