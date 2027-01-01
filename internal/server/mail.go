package server

import (
	"context"
	"log/slog"

	"underswell/internal/auth"
	"underswell/internal/mailer"
)

// newMail makes the desk of the mail, its secret sealed under the TOTP key; nothing runs before runMail.
func newMail(store mailer.Store, key auth.KeyLoader, console string, log *slog.Logger) (*mailer.Desk, error) {
	k, err := key()
	if err != nil {
		return nil, err
	}
	sealer, err := auth.NewSealer(k)
	if err != nil {
		return nil, err
	}
	return mailer.NewDesk(store, sealer, console, log)
}

// pagedMail is the desk as the pages' routes see it, with whether the console that is served has a page that opens a
// mailed link (the rule of underswell password-link: one placed). Without one no link is mailed, and the former one
// stays good; mail that carries no link goes all the same.
type pagedMail struct {
	*mailer.Desk
	pages func() bool
}

// Opens says whether a mailed link has a page to open.
func (m pagedMail) Opens() bool { return m.pages() }

// runMail ends the mails a former run lost and starts the worker, once nothing else can refuse the start. The worker
// ends with ctx, so the mail being sent is cut when the server is told to stop; stop also waits until every mail that
// was waiting is written as not sent.
func runMail(ctx context.Context, desk *mailer.Desk) (stop func()) {
	desk.Settle(ctx, 0)
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		desk.Run(ctx)
	}()
	return func() { cancel(); <-done }
}
