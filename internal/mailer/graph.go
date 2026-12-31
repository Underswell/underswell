package mailer

// Sending by Microsoft Graph: the message as JSON to the mailbox's sendMail, asked not to be kept in Sent Items (the
// MIME form cannot say that); an administrator's rule of a mailbox may still keep a copy, and the open link is then
// readable there. 202 is accepted (Microsoft Graph, user: sendMail). One
// request, never a second one. Microsoft writes the date and the message's id.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"underswell/internal/authstate"
)

// graphMail is the body of sendMail in its JSON form.
type graphMail struct {
	Message graphMessage `json:"message"`
	// never omitted: the default is to keep a copy
	SaveToSentItems bool `json:"saveToSentItems"`
}

type graphMessage struct {
	Subject string           `json:"subject"`
	Body    graphBody        `json:"body"`
	To      []graphRecipient `json:"toRecipients"`
	From    graphRecipient   `json:"from"`
}

type graphBody struct {
	ContentType string `json:"contentType"`
	Content     string `json:"content"`
}

type graphRecipient struct {
	EmailAddress struct {
		Address string `json:"address"`
	} `json:"emailAddress"`
}

func recipient(address string) (r graphRecipient) {
	r.EmailAddress.Address = address
	return r
}

// Send implements Sender.
func (g Graph) Send(ctx context.Context, m Message) Outcome {
	if ctx.Err() != nil {
		return Outcome{End: NotSent}
	}
	switch {
	case !authstate.MailAddress(m.From):
		return Outcome{End: Refused, Step: SenderRefused}
	case !authstate.MailAddress(m.To):
		return Outcome{End: Refused, Step: RecipientRefused}
	case strings.ContainsAny(m.Subject, "\r\n"):
		return Outcome{End: Refused, Step: Other}
	}
	text, err := json.Marshal(graphMail{Message: graphMessage{Subject: m.Subject, Body: graphBody{ContentType: "Text", Content: m.Text},
		To: []graphRecipient{recipient(m.To)}, From: recipient(m.From)}, SaveToSentItems: false})
	if err != nil {
		return Outcome{End: Refused, Step: Other}
	}
	limit := g.limit
	if limit == 0 {
		limit = sendLimit
	}
	// one deadline for the token and the message
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	token, out := g.token(ctx)
	if out != nil {
		return *out
	}
	address := graphBase + "v1.0/users/" + url.PathEscape(g.mailbox) + "/sendMail"
	r, handed, err := g.post(ctx, address, "application/json", token, string(text), 0)
	switch {
	case err != nil && handed:
		return Outcome{End: Unknown, Step: NoAnswer}
	case err != nil:
		return *unreached(err)
	}
	end := func(e End, step Step) Outcome { return Outcome{End: e, Step: step, Code: r.status} }
	switch {
	case r.status == http.StatusAccepted:
		return Outcome{End: Accepted}
	case r.status == http.StatusUnauthorized:
		g.tokens.drop(token)
		return end(Refused, Token)
	case r.status == http.StatusForbidden, r.status == http.StatusNotFound:
		return end(Refused, SenderRefused)
	case r.status >= 300 && r.status < 500:
		return end(Refused, Other)
	}
	// a failure of theirs, or a success that the document does not name: it may have gone
	return end(Unknown, Other)
}
