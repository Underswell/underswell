package authcmd

// The machine's part of "who did what" (users design v3, section 6): a command that changes something writes the same
// rows as the console, by the way "host". One wrapper round Run: the line is added when the command opens its storage,
// before its work, and the result after it. A command that only reads writes nothing. No name of a person is stored,
// and never a secret.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"underswell/internal/auth"
	"underswell/internal/did"
	"underswell/internal/exclusions"
	"underswell/internal/imagetrust"
	"underswell/internal/pkgsource"
	"underswell/internal/storage"
)

// hostActs is each command that changes something, with its act.
var hostActs = map[string]did.Act{
	"first-account": did.FirstAccountMade, "password-link": did.LinkMade,
	"mint-pm-token": did.TokenMade, "mint-owner-token": did.TokenMade, "mint-agent-token": did.TokenMade,
	"revoke-pm-token": did.TokenRevoked, "revoke-owner-token": did.TokenRevoked, "revoke-agent-token": did.TokenRevoked,
	"totp-on": did.TOTPOn, "totp-off": did.TOTPOff,
	"register-runner": did.RunnerRegistered, "register-runner-token": did.RunnerTokenMade,
	"revoke-runner-token": did.RunnerTokenRevoked, "retire-runner": did.RunnerRetired,
	"sources-add": did.SourceAdded, "sources-set": did.SourceChanged, "sources-remove": did.SourceRemoved,
	"sources-credential": did.SourceSecretSet,
	"images-trust":       did.ImageTrustSet, "images-untrust": did.ImageTrustSet,
	"exclusions-add": did.ExclusionsSet, "exclusions-remove": did.ExclusionsSet, "exclusions-clear": did.ExclusionsSet,
}

// firstInsert is the limit of the line's insert, the wait for a connection included.
const firstInsert = 5 * time.Second

// hostLine is the line of one command. A nil one is a command that writes none. What it names comes from the options
// the command itself parsed: a command says it after its parse and before it opens its storage, and only a name or
// an id that passed the command's check.
type hostLine struct {
	act     did.Act
	thing   did.Thing
	subject string
	outcome did.Outcome
	silent  bool
	writer  *storage.ActWriter
	id      int64
	closers []func()
}

func newHostLine(args []string) *hostLine {
	if len(args) == 0 {
		return nil
	}
	act, ok := hostActs[args[0]]
	if !ok {
		return nil
	}
	return &hostLine{act: act}
}

// about is what the command is done to.
func (l *hostLine) about(t did.Thing) {
	if l != nil {
		l.thing = t
	}
}

// aboutAccount is the account the command made or is about.
func (l *hostLine) aboutAccount(id string) {
	if l != nil {
		l.subject = id
	}
}

// aboutUser names the person of username. A line whose person cannot be read names nobody.
func (l *hostLine) aboutUser(ctx context.Context, store *storage.AuthStore, username string) {
	if l == nil {
		return
	}
	if a, err := store.AccountByUsername(ctx, username); err == nil {
		l.aboutAccount(a.ID)
	}
}

// aboutHolder names the person whose token id is.
func (l *hostLine) aboutHolder(ctx context.Context, store *storage.AuthStore, id string) {
	if l == nil {
		return
	}
	if account, err := store.BearerAccount(ctx, id); err == nil {
		l.aboutAccount(account)
	}
}

// silence is a command that, as parsed, changes nothing: it writes no line.
func (l *hostLine) silence() {
	if l != nil {
		l.silent = true
	}
}

// begin adds the line, once, before the command's work. Without it the command does not run.
func (l *hostLine) begin(ctx context.Context, w *storage.ActWriter) error {
	if l.writer != nil || l.silent {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, firstInsert)
	defer cancel()
	id, err := w.Begin(ctx, storage.Act{Via: "host", Act: string(l.act), Place: "uw-auth"})
	if err != nil {
		return fmt.Errorf("the record of who did what is not available; nothing was done: %w", err)
	}
	l.writer, l.id = w, id
	return nil
}

// opener is open with the line begun on what it opens; the storage is closed after the result is stored.
func (l *hostLine) opener(open Opener) Opener {
	if l == nil || open == nil {
		return open
	}
	return func(ctx context.Context, o Options) (*storage.AuthStore, func(), error) {
		store, closeStore, err := open(ctx, o)
		if err != nil {
			return nil, nil, err
		}
		if err := l.begin(ctx, store.Acts()); err != nil {
			closeStore()
			return nil, nil, err
		}
		l.closers = append(l.closers, closeStore)
		return store, func() {}, nil
	}
}

// finish stores how the command ended: what the command said, else done on success and unknown on a failure.
func (l *hostLine) finish(ctx context.Context, code int) error {
	if l == nil {
		return nil
	}
	defer func() {
		for _, c := range slices.Backward(l.closers) {
			c()
		}
	}()
	if l.writer == nil {
		return nil
	}
	outcome := l.outcome
	switch {
	case outcome != "":
	case code == 0:
		outcome = did.Done
	default:
		outcome = did.Unknown
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return l.writer.End(ctx, storage.ActEnd{ActID: l.id, Step: did.Work, Result: did.Result{Outcome: outcome, SubjectID: l.subject, Thing: l.thing}})
}

// gone says why there was nothing to take away: already for one of this kind that was taken away before, refused for
// one that is absent or of another kind, and nothing when that could not be read.
func (l *hostLine) gone(before bool, err error) {
	switch {
	case err != nil:
	case before:
		l.say(did.Already)
	default:
		l.say(did.Refused)
	}
}

// say is what a command knows of its own end.
func (l *hostLine) say(o did.Outcome) {
	if l != nil {
		l.outcome = o
	}
}

// failed says what an error tells for certain: found before any write, or nothing was there to change. Any other
// leaves the end unknown.
func (l *hostLine) failed(err error) {
	is := func(known ...error) bool {
		return slices.ContainsFunc(known, func(k error) bool { return errors.Is(err, k) })
	}
	switch {
	case l == nil:
	case is(auth.ErrTOTPAlreadyOff, auth.ErrTOTPAlreadyOn),
		l.act == did.SourceRemoved && is(pkgsource.ErrNoSource),
		l.act == did.ExclusionsSet && is(exclusions.ErrNoneExcluded),
		l.act == did.ImageTrustSet && is(imagetrust.ErrNoSetting):
		l.say(did.Already)
	case is(auth.ErrUnauthenticated, auth.ErrRateLimited, auth.ErrInvalidCode, storage.ErrFirstAccountExists, storage.ErrNoAccount,
		imagetrust.ErrRefused, imagetrust.ErrHost, imagetrust.ErrMoved, exclusions.ErrProject, exclusions.ErrNotExcluded,
		exclusions.ErrNotOwner, exclusions.ErrNoName, exclusions.ErrReason, exclusions.ErrTooMany, storage.ErrExclusionsRefused, storage.ErrExclusionsMoved,
		pkgsource.ErrRefused, pkgsource.ErrMoved, pkgsource.ErrName, pkgsource.ErrNoSource, pkgsource.ErrInvalid):
		l.say(did.Refused)
	}
}
