package auth

import (
	"context"
	"crypto/rand"
	"errors"
	"net/mail"
	"strings"
	"unicode"
	"unicode/utf8"

	"underswell/internal/authstate"
	"underswell/internal/onekey"
)

// Link is a new link: Key is shown once and never stored. Email is set when the link waits to be mailed there.
type Link struct{ ID, Key, Email string }

// Invite makes the link by which somebody new enters. email may be empty; byMail asks that it be mailed.
func (s *Service) Invite(ctx context.Context, p Principal, username, email string, byMail bool) (Link, error) {
	if err := ValidateUsername(username); err != nil {
		return Link{}, err
	}
	if email != "" {
		if err := ValidateEmail(email); err != nil {
			return Link{}, err
		}
	}
	return s.makeLink(ctx, p, authstate.NewLink{Purpose: "invite", Username: username, Email: email, Mail: byMail})
}

// Reinvite ends an open invitation and makes another for the same person.
func (s *Service) Reinvite(ctx context.Context, p Principal, invitationID string, byMail bool) (Link, error) {
	return s.makeLink(ctx, p, authstate.NewLink{Purpose: "invite", Replaces: invitationID, Mail: byMail})
}

// PasswordLink makes the link by which another person chooses her password.
func (s *Service) PasswordLink(ctx context.Context, p Principal, accountID string) (Link, error) {
	return s.makeLink(ctx, p, authstate.NewLink{Purpose: "password", AccountID: accountID})
}

// CancelInvitation ends an open invitation.
func (s *Service) CancelInvitation(ctx context.Context, p Principal, invitationID string) error {
	if p.Via != ViaSession {
		return ErrNeedsSession
	}
	return gone(s.store.CancelInvitation(ctx, p.AccountID, p.Via, []byte(p.session), invitationID))
}

// makeLink is the one path that makes a link from a browser session: it draws the key and gives the store its digest.
func (s *Service) makeLink(ctx context.Context, p Principal, n authstate.NewLink) (Link, error) {
	if p.Via != ViaSession {
		return Link{}, ErrNeedsSession
	}
	key, err := onekey.NewCode(rand.Reader)
	if err != nil {
		return Link{}, err
	}
	n.ID, n.KeyDigest, n.ActorID, n.Via = newUUID(), onekey.Sum(key), p.AccountID, p.Via
	n.Session = []byte(p.session)
	var to string
	n.To = &to
	if err := s.store.MakeLink(ctx, n); err != nil {
		return Link{}, gone(err)
	}
	return Link{ID: n.ID, Key: key, Email: to}, nil
}

// gone turns the refusal of a caller who was removed, or whose session ended, meanwhile into what every request of hers gets.
func gone(err error) error {
	if errors.Is(err, authstate.ErrAccountChanged) || errors.Is(err, authstate.ErrNoSession) {
		return ErrUnauthenticated
	}
	return err
}

// ValidateEmail accepts exactly one bare address, at most 254 bytes, with no space or control character: headers are
// built from it (users design v3, section 2).
func ValidateEmail(email string) error {
	a, err := mail.ParseAddress(email)
	// the same addresses the sending takes: no link is made for one that could never be mailed
	if err != nil || a.Address != email || !authstate.MailAddress(email) || !utf8.ValidString(email) ||
		strings.ContainsFunc(email, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return ErrEmail
	}
	return nil
}

// LinkState says whether a key still works. What has not the form of a key is gone without a question.
func (s *Service) LinkState(ctx context.Context, key string) (authstate.LinkState, error) {
	if !onekey.ParseCode(key) {
		return authstate.LinkState{State: "gone"}, nil
	}
	return s.store.LinkState(ctx, onekey.Sum(key))
}

// Entered is a new person, inside.
type Entered struct {
	SignedIn
	AccountID    string
	AddressTaken bool
}

// Enter makes the account of an invitation with the password she chose and opens her session. The slow password hash
// runs only after the key was found good. Once the account is stored the link is used and the answer is no error:
// without a session, Unopened says why, and she signs in.
func (s *Service) Enter(ctx context.Context, key string, password []byte) (Entered, error) {
	id := newUUID()
	var joined authstate.Joined
	err := s.byLink(ctx, key, "invite", password, func(hash string) error {
		// TOTP is off; the sealed secret is there for the day she turns it on, as for the first account.
		sealed, err := s.sealer.Seal(id, randomBytes(TOTPSecretSize))
		if err != nil {
			return err
		}
		joined, err = s.store.EnterByInvitation(ctx, onekey.Sum(key), authstate.Invitee{ID: id, PasswordHash: hash, TOTPSealed: sealed})
		return err
	})
	if err != nil {
		return Entered{}, err
	}
	// a new account: its credential version is the first one
	signed := s.signedByLink(ctx, authstate.Account{ID: id, Username: joined.Username, CredentialVersion: 1})
	return Entered{SignedIn: signed, AccountID: id, AddressTaken: joined.AddressTaken}, nil
}
