package mailer

import (
	"context"
	"time"

	"underswell/internal/authstate"
)

// pairStore is where a new pair waits.
type pairStore interface {
	SetMailPair(ctx context.Context, actorID string, sealer authstate.MailSealer, seen string, secret, certificate []byte) error
	MailPair(ctx context.Context, sealer authstate.MailSealer) ([]byte, error)
	DropMailPair(ctx context.Context, actorID, seen string) (int, error)
	MailView(ctx context.Context, sealer authstate.MailSealer) (authstate.MailView, error)
}

// CertFile is a certificate that may be given out, and the day it ends; a zero one is none.
type CertFile struct {
	PEM   []byte
	Until time.Time
}

// View is all that the page reads, of one moment: the settings, the certificate of the pair in use and of the one that
// waits, never a key. A pair that cannot be opened is said as such.
type View struct {
	Settings                       authstate.MailSettings
	Used, Waiting                  CertFile
	Pair                           string // the name of the waiting pair, "" when none waits
	UsedUnreadable, PairUnreadable bool
}

// MakePair makes a new pair that waits for a save, in the place of the one named seen ("" for none), and gives its
// name; the one in use stays.
func (d *Desk) MakePair(ctx context.Context, actorID, seen string) (string, error) {
	secret, certificate, err := NewPair(d.now())
	if err != nil {
		return "", err
	}
	if err := d.store.SetMailPair(ctx, actorID, d.sealer, seen, secret, certificate); err != nil {
		return "", err
	}
	return authstate.PairName(certificate), nil
}

// View reads the settings and both certificates.
func (d *Desk) View(ctx context.Context) (View, error) {
	got, err := d.store.MailView(ctx, d.sealer)
	if err != nil {
		return View{}, err
	}
	v := View{Settings: got.Settings, Pair: got.Pair}
	read := func(secret []byte) (CertFile, bool) {
		file, until, err := PairCertificate(secret)
		return CertFile{PEM: file, Until: until}, err != nil
	}
	if got.Settings.Kind == authstate.MailMicrosoft {
		v.Used, v.UsedUnreadable = read(got.Secret)
	}
	if got.Pair != "" {
		v.Waiting, v.PairUnreadable = read(got.PairSecret)
	}
	return v, nil
}
