package mailer

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"underswell/internal/authstate"
	"underswell/internal/did"
)

// The limits of the sending (users design v3, section 7).
const (
	queueSize = 100             // mails that wait, in memory only: the key of a link exists nowhere else
	queueLife = 5 * time.Minute // one that waited longer is not begun
	markLimit = 5 * time.Second // the write of how a mail ended, also while the server stops
	// abandoned is the age at which a mail still waiting was lost, its end not written; lookEvery how often that is looked for
	abandoned = queueLife + 2*sendLimit
	lookEvery = time.Minute
)

// Settings reads how mail is sent, the secret opened; the store's MailSecret with its sealer.
type Settings func(ctx context.Context) (authstate.MailSettings, []byte, error)

// Links is what the worker asks and writes about the link of a mail.
type Links interface {
	// ClaimLinkMail takes the mail of a link to be sent, once: false when it was taken or ended before, or the link
	// is no longer open and bound to the account as it is. revision is that of the settings it is about to use:
	// authstate.ErrMailChanged when they were saved or removed since, and nothing is taken.
	ClaimLinkMail(ctx context.Context, linkID string, revision int) (bool, error)
	// SettleAbandonedMail ends the mails that have waited age and more: claimed ones as not known, else as not sent.
	SettleAbandonedMail(ctx context.Context, age time.Duration) error
	// EndLinkMail writes how a claimed mail ended on the link and as the result of its act, step mail.
	EndLinkMail(ctx context.Context, linkID, end string, result did.Result) error
	// DropLinkMail writes that a mail was not sent, only when nobody has claimed it.
	DropLinkMail(ctx context.Context, linkID string, result did.Result) error
}

// Job is one mail. With a LinkID it carries a link, is sent once and its end is written; without one it is a notice,
// which nothing records. The sender's address is the settings' at the time it begins.
type Job struct {
	LinkID, To, Subject, Text string
	// With, for a notice, is the sending as it was before it was changed; nil uses the saved settings.
	With *Former
}

// Former is how mail was sent before a change, the secret opened. It is kept in memory only.
type Former struct {
	Kind, From string
	Fields     map[string]string
	Secret     []byte
}

type queued struct {
	Job
	at time.Time
}

// Worker sends the mails with a link, one at a time.
type Worker struct {
	settings Settings
	links    Links
	log      *slog.Logger
	// from, now and limit are fields so that a test can replace them.
	from  func(kind string, fields map[string]string, secret []byte) (Sender, error)
	now   func() time.Time
	limit time.Duration
	// tokens is where the saved settings' short token is kept.
	tokens *tokenCache

	mu      sync.Mutex
	stopped bool
	queue   chan queued
}

// NewWorker makes the worker; nothing is sent before Run.
func NewWorker(settings Settings, links Links, log *slog.Logger) *Worker {
	tokens := &tokenCache{}
	return &Worker{settings: settings, links: links, log: log, from: senderWith(tokens), tokens: tokens, now: time.Now, limit: sendLimit,
		queue: make(chan queued, queueSize)}
}

// senderWith makes the sender of the settings; Microsoft's keeps its short token in tokens.
func senderWith(tokens *tokenCache) func(string, map[string]string, []byte) (Sender, error) {
	return func(kind string, fields map[string]string, secret []byte) (Sender, error) {
		if kind == authstate.MailMicrosoft {
			return graphFrom(fields, secret, tokens)
		}
		return FromSettings(kind, fields, secret)
	}
}

// ofRevision binds a sender to the saved settings it was made of. Settings only typed, revision 0, keep no token
// and get none that is kept.
func ofRevision(s Sender, revision int) Sender {
	g, microsoft := s.(Graph)
	if !microsoft {
		return s
	}
	g.revision = revision
	if revision == 0 {
		g.tokens = &tokenCache{}
	}
	return g
}

// Submit puts a mail in the queue and says so. When the queue is full or the worker has stopped, it ends at once as
// not sent.
func (w *Worker) Submit(j Job) bool {
	w.mu.Lock()
	taken := false
	if !w.stopped {
		select {
		case w.queue <- queued{j, w.now()}:
			taken = true
		default:
		}
	}
	w.mu.Unlock()
	if !taken {
		w.drop(j.LinkID)
	}
	return taken
}

// Run sends until ctx ends. The mail that is being sent is then cut and those that wait end as not sent; it
// returns when every one of them is written.
func (w *Worker) Run(ctx context.Context) {
	look := time.NewTicker(lookEvery)
	defer look.Stop()
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case <-look.C:
			w.Settle(ctx, abandoned)
		case q := <-w.queue:
			w.send(ctx, q)
		}
	}
	w.mu.Lock()
	w.stopped = true
	w.mu.Unlock()
	notices := 0
	for {
		select {
		case q := <-w.queue:
			if q.LinkID == "" {
				notices++
			}
			w.drop(q.LinkID)
		default:
			w.lost(notices)
			return
		}
	}
}

// send is one mail, with one limit for all of it. What can fail without the link is done first: from the claim on
// this mail is never sent again.
func (w *Worker) send(ctx context.Context, q queued) {
	if ctx.Err() != nil || w.now().Sub(q.at) >= queueLife {
		if q.LinkID == "" {
			w.lost(1)
		}
		w.drop(q.LinkID)
		return
	}
	ctx, cancel := context.WithTimeout(ctx, w.limit)
	defer cancel()
	if q.LinkID == "" {
		w.notice(ctx, q.Job)
		return
	}
	sender, from := w.claim(ctx, q.LinkID)
	if sender == nil {
		w.drop(q.LinkID)
		return
	}
	w.end(q.LinkID, sender.Send(ctx, Message{From: from, To: q.To, Subject: q.Subject, Text: q.Text}))
}

// notice sends a mail that carries no link, with the settings as they are.
func (w *Worker) notice(ctx context.Context, j Job) {
	f, revision := j.With, 0 // the former sending keeps no token and takes none
	if f == nil {
		set, secret, err := w.settings(ctx)
		if err != nil {
			w.failed("read the settings", err)
			return
		}
		f, revision = &Former{Kind: set.Kind, From: set.From, Fields: set.Fields, Secret: secret}, set.Revision
	}
	sender, err := w.from(f.Kind, f.Fields, f.Secret)
	sender = ofRevision(sender, revision)
	if err != nil {
		w.failed("use the settings", err)
		return
	}
	if o := sender.Send(ctx, Message{From: f.From, To: j.To, Subject: j.Subject, Text: j.Text}); o.End != Accepted {
		w.log.Warn("a notice was not accepted", "end", o.End, "step", o.Step, "code", o.Code)
	}
}

// claim reads the settings and takes the mail under them; settings saved or removed meanwhile are read again. No
// sender: the mail is not to be sent.
func (w *Worker) claim(ctx context.Context, linkID string) (Sender, string) {
	for range 3 {
		set, secret, err := w.settings(ctx)
		if err != nil {
			w.failed("read the settings", err)
			return nil, ""
		}
		sender, err := w.from(set.Kind, set.Fields, secret)
		sender = ofRevision(sender, set.Revision)
		if err != nil {
			w.failed("use the settings", err)
			return nil, ""
		}
		claimed, err := w.links.ClaimLinkMail(ctx, linkID, set.Revision)
		switch {
		case errors.Is(err, authstate.ErrMailChanged):
			continue
		case err != nil:
			w.failed("claim the mail of a link", err)
			return nil, ""
		case !claimed:
			return nil, ""
		}
		return sender, set.From
	}
	return nil, ""
}

// Settle ends the mails that were lost without an end.
func (w *Worker) Settle(ctx context.Context, age time.Duration) {
	ctx, cancel := context.WithTimeout(ctx, markLimit)
	defer cancel()
	if err := w.links.SettleAbandonedMail(ctx, age); err != nil {
		w.failed("end the mails that were lost", err)
	}
}

func (w *Worker) end(linkID string, o Outcome) {
	ctx, cancel := context.WithTimeout(context.Background(), markLimit)
	defer cancel()
	if err := w.links.EndLinkMail(ctx, linkID, string(o.End), o.Result()); err != nil {
		w.failed("write how a mail ended", err)
	}
}

func (w *Worker) drop(linkID string) {
	if linkID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), markLimit)
	defer cancel()
	if err := w.links.DropLinkMail(ctx, linkID, Outcome{End: NotSent}.Result()); err != nil {
		w.failed("write that a mail was not sent", err)
	}
}

// lost says how many mails without a link will not be sent: nothing else records them. No address and no text.
func (w *Worker) lost(notices int) {
	if notices > 0 {
		w.log.Warn("notices were not sent", "count", notices)
	}
}

// failed logs by the class of the cause only: an error may hold an address or a row.
func (w *Worker) failed(what string, err error) {
	w.log.Error("mail internal error", "what", what, "class", authstate.ErrClass(err))
}

// Told is the end, step and number that a line of who did what stands for.
func Told(outcome, about string) (End, Step, int) {
	end := Refused
	switch did.Outcome(outcome) {
	case did.Done:
		return Accepted, "", 0
	case did.Unknown:
		end = Unknown
	}
	if about == string(NotSent) {
		return NotSent, "", 0
	}
	code := 0
	if i := strings.LastIndexByte(about, '_'); i >= 0 {
		if n, err := strconv.Atoi(about[i+1:]); err == nil {
			code, about = n, about[:i]
		}
	}
	return end, Step(about), code
}

// Result is the outcome as a line of who did what: not sent is refused; the step and the server's number, or that
// it was not sent, are the short word about it.
func (o Outcome) Result() did.Result {
	r := did.Result{Outcome: did.Refused, About: string(o.Step)}
	switch o.End {
	case Accepted:
		r.Outcome = did.Done
	case Unknown:
		r.Outcome = did.Unknown
	case NotSent:
		r.About = string(NotSent)
	}
	if o.Code != 0 {
		r.About += "_" + strconv.Itoa(o.Code)
	}
	return r
}
