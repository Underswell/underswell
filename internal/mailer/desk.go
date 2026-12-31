package mailer

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"sync"
	"time"

	"underswell/internal/authstate"
	"underswell/internal/did"
)

// Store is what the mail keeps: the settings, and what the worker asks about a link.
type Store interface {
	Links
	MailSettings(ctx context.Context) (authstate.MailSettings, error)
	MailSecret(ctx context.Context, sealer authstate.MailSealer) (authstate.MailSettings, []byte, error)
	SaveMailSettings(ctx context.Context, actorID string, sealer authstate.MailSealer, in authstate.MailSave) (int, error)
	// MailTestBegin writes the line of a test message before it goes out, MailTestEnd how it ended. revision is
	// that of the saved settings it used, 0 for settings only typed.
	MailTestBegin(ctx context.Context, actorID string) (int64, error)
	MailTestEnd(ctx context.Context, act int64, revision int, result did.Result) error
	RemoveMail(ctx context.Context, actorID string, seen int, pair string) (int, error)
	pairStore
}

// Desk is the mail of one installation: its settings and its one worker.
type Desk struct {
	*Worker
	store  Store
	sealer authstate.MailSealer
	log    *slog.Logger
	// console is the address of the console as its owner configured it, never one a request says.
	console string

	later chan func(context.Context) // jobs that wait, in memory only

	mu    sync.Mutex
	tests []time.Time // the test messages of the last hour
}

// NewDesk makes the desk; its worker sends once Run is called.
func NewDesk(store Store, sealer authstate.MailSealer, console string, log *slog.Logger) (*Desk, error) {
	if store == nil || sealer == nil || console == "" || log == nil {
		return nil, errors.New("mailer: the desk needs a store, a sealer, the console's address and a log")
	}
	settings := func(ctx context.Context) (authstate.MailSettings, []byte, error) {
		return store.MailSecret(ctx, sealer)
	}
	return &Desk{Worker: NewWorker(settings, store, log), store: store, sealer: sealer, console: console, log: log,
		later: make(chan func(context.Context), queueSize)}, nil
}

// Later runs job in the background, one at a time, in the order given. When too many wait it is dropped and nothing
// is said.
func (d *Desk) Later(job func(context.Context)) {
	select {
	case d.later <- job:
	default:
	}
}

// Run does the jobs and sends the mails until ctx ends; jobs still waiting then are dropped.
func (d *Desk) Run(ctx context.Context) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-ctx.Done():
				return
			case job := <-d.later:
				if ctx.Err() == nil {
					job(ctx)
				}
			}
		}
	}()
	d.Worker.Run(ctx)
	<-done
}

// Choices are the kinds of sending this release has.
func (d *Desk) Choices() []string {
	return []string{authstate.MailPassword, authstate.MailService, authstate.MailRelay, authstate.MailMicrosoft}
}

// Former is how mail is sent now, to tell of a change with it afterwards; nil when none is saved.
func (d *Desk) Former(ctx context.Context) (*Former, error) {
	set, secret, err := d.store.MailSecret(ctx, d.sealer)
	if errors.Is(err, authstate.ErrNoMail) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &Former{Kind: set.Kind, From: set.From, Fields: set.Fields, Secret: secret}, nil
}

// Save stores new settings over the revision the person saw.
func (d *Desk) Save(ctx context.Context, actorID string, in authstate.MailSave) (int, error) {
	return d.changed(d.store.SaveMailSettings(ctx, actorID, d.sealer, in))
}

// Remove forgets how mail is sent, over the revision and the waiting pair the person saw.
func (d *Desk) Remove(ctx context.Context, actorID string, seen int, pair string) (int, error) {
	return d.changed(d.store.RemoveMail(ctx, actorID, seen, pair))
}

// changed forgets the token of the settings that are no more, once they are saved or removed.
func (d *Desk) changed(revision int, err error) (int, error) {
	if err == nil {
		d.tokens.forget(revision)
	}
	return revision, err
}

// DropPair forgets the waiting pair the person saw, and nothing else.
func (d *Desk) DropPair(ctx context.Context, actorID, pair string) (int, error) {
	return d.store.DropMailPair(ctx, actorID, pair)
}

// The test message is a fixed text with no link (users design v3, section 7).
const (
	testSubject = "Underswell test message"
	testText    = "This is a test message from Underswell. Sending mail works.\n"
	testsHourly = 10 // for the whole installation
)

// Test sends the test message now, not through the queue, so that the person is told how it ended. With unsaved nil
// the saved settings are used; else those of the page, where no secret means the stored one, only for the same kind
// and fields: it never goes to a new place.
func (d *Desk) Test(ctx context.Context, actorID, to string, unsaved *authstate.MailSave) (Outcome, error) {
	if !authstate.MailAddress(to) {
		return Outcome{}, authstate.ErrMailInput
	}
	ctx, cancel := context.WithTimeout(ctx, d.limit)
	defer cancel()
	sender, from, revision, err := d.testSender(ctx, unsaved)
	if err != nil {
		return Outcome{}, err
	}
	if !d.mayTest() {
		return Outcome{}, authstate.ErrMailTooMany
	}
	// no message goes out without the line that says who asked for it
	act, err := d.store.MailTestBegin(ctx, actorID)
	if err != nil {
		return Outcome{}, err
	}
	o := sender.Send(ctx, Message{From: from, To: to, Subject: testSubject, Text: testText})
	// the end is written also when she has left the page meanwhile
	actx, done := context.WithTimeout(context.WithoutCancel(ctx), markLimit)
	defer done()
	if err := d.store.MailTestEnd(actx, act, revision, o.Result()); err != nil {
		d.failed("write how a test ended", err)
	}
	return o, nil
}

func (d *Desk) testSender(ctx context.Context, unsaved *authstate.MailSave) (Sender, string, int, error) {
	var revision int
	var kind, from string
	var fields map[string]string
	var secret []byte
	if unsaved != nil {
		kind, from, fields, secret = unsaved.Kind, unsaved.From, authstate.CanonicalMailFields(unsaved.Kind, unsaved.Fields), unsaved.Secret
		if err := authstate.CheckMailFields(kind, fields); err != nil {
			return nil, "", 0, err
		}
		if !authstate.MailAddress(from) || kind == authstate.MailRelay && secret != nil {
			return nil, "", 0, authstate.ErrMailInput
		}
	}
	if unsaved != nil && kind == authstate.MailMicrosoft {
		// never a typed pair; a waiting one is what a save would put in use
		if secret != nil {
			return nil, "", 0, authstate.ErrMailInput
		}
		var err error
		if secret, err = d.store.MailPair(ctx, d.sealer); err != nil {
			return nil, "", 0, err
		}
	}
	if unsaved == nil || secret == nil && kind != authstate.MailRelay {
		set, stored, err := d.store.MailSecret(ctx, d.sealer)
		switch {
		case unsaved == nil && err != nil:
			return nil, "", 0, err
		case unsaved == nil:
			kind, from, fields, revision = set.Kind, set.From, set.Fields, set.Revision
		case errors.Is(err, authstate.ErrNoMail) || err == nil && (set.Kind != kind || !maps.Equal(set.Fields, fields)):
			return nil, "", 0, authstate.MailSecretAsked(kind)
		case err != nil:
			return nil, "", 0, err
		}
		secret = stored
	}
	if err := authstate.CheckMailSecret(kind, fields, secret); err != nil {
		return nil, "", 0, err
	}
	sender, err := d.from(kind, fields, secret)
	return ofRevision(sender, revision), from, revision, err
}

// mayTest counts a test message in, when the hour still has room.
func (d *Desk) mayTest() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.now()
	for len(d.tests) > 0 && now.Sub(d.tests[0]) >= time.Hour {
		d.tests = d.tests[1:]
	}
	if len(d.tests) >= testsHourly {
		return false
	}
	d.tests = append(d.tests, now)
	return true
}
