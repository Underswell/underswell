package authweb

import (
	"context"
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/authstate"
	"underswell/internal/mailer"
)

// MailPairs are the key pairs of Microsoft 365: one is made here, and only certificates come out. A pair is named by
// its certificate's SHA-256.
type MailPairs interface {
	MakePair(ctx context.Context, actorID, seen string) (string, error)
	DropPair(ctx context.Context, actorID, pair string) (int, error)
}

// addCertificates says until when the certificate in use lasts, and of a pair that waits its name and the same.
func addCertificates(answer map[string]any, v mailer.View) {
	if v.Used.PEM != nil {
		answer["certificate_until"] = instant(v.Used.Until)
	}
	if v.UsedUnreadable {
		answer["certificate_unreadable"] = true
	}
	if v.Pair != "" {
		answer["pair"] = v.Pair
	}
	if v.Waiting.PEM != nil {
		answer["pair_until"] = instant(v.Waiting.Until)
	}
	if v.PairUnreadable {
		answer["pair_unreadable"] = true
	}
}

func (h *handler) newMailPair(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	var body struct {
		Password string `json:"password"`
		Pair     string `json:"pair"`
	}
	if err := decodeObject(r, &body); err != nil {
		refuse(w, http.StatusBadRequest, "body must be {password, pair}")
		return
	}
	if !h.reentered(w, r, p, body.Password) {
		return
	}
	name, err := h.mail.MakePair(r.Context(), p.AccountID, body.Pair)
	if err != nil {
		h.failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"pair": name})
}

// mailCertificate is the file to upload: of the pair that waits, else of the one in use. The one who asks names the
// waiting pair she saw ("" for none): another one is a conflict, never a certificate she did not mean.
func (h *handler) mailCertificate(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	ctx, cancel := context.WithTimeout(r.Context(), mailWait)
	defer cancel()
	v, err := h.mail.View(ctx)
	if err != nil {
		h.failed(w, r, err)
		return
	}
	if r.URL.Query().Get("pair") != v.Pair {
		h.failed(w, r, authstate.ErrMailChanged)
		return
	}
	file, unreadable := v.Used.PEM, v.UsedUnreadable
	if v.Pair != "" {
		file, unreadable = v.Waiting.PEM, v.PairUnreadable
	}
	switch {
	case unreadable:
		refuse(w, http.StatusConflict, "this key pair cannot be opened; make a new one")
		return
	case file == nil:
		refuse(w, http.StatusNotFound, "there is no certificate yet")
		return
	}
	w.Header().Set("Content-Type", "application/x-pem-file")
	w.Header().Set("Content-Disposition", `attachment; filename="underswell-mail.cer"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(file)
}
