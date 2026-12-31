// Package auth is the sign-in of Underswell: local accounts with an argon2id password and a TOTP
// second factor, server-side sessions in PostgreSQL, and bearer tokens for the CLI. It knows
// nothing of HTTP; internal/authweb carries it. Everything it stores goes through the Store port,
// implemented by the uw_auth adapter.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"time"

	"underswell/internal/authstate"
)

var (
	// ErrUnauthenticated is every refused credential: absent, unknown, wrong, replayed, expired
	// or revoked. The caller never learns which.
	// ErrEmail refuses what is not one bare address.
	ErrEmail           = errors.New("not one e-mail address")
	ErrUnauthenticated = errors.New("not authenticated")
	// ErrRateLimited is a sign-in refused by the limit, before any credential is checked.
	ErrRateLimited = errors.New("too many sign-in attempts; wait for the window to pass")
	// ErrNeedsSession is a bearer principal asking for what only a browser session may do.
	ErrNeedsSession = errors.New("this needs a browser session")
	// ErrUnknownToken is a revocation of a token the account does not hold, or holds revoked.
	ErrUnknownToken = errors.New("unknown token")
	// ErrInvalidCode is a wrong code for a pending sign-in challenge, which stays usable.
	ErrInvalidCode = errors.New("invalid code")
	// ErrChallengeExpired is a sign-in challenge that is unknown, ended, used or past its last code.
	ErrChallengeExpired = errors.New("challenge expired")
)

// How a principal authenticated.
const (
	ViaSession = "session"
	ViaBearer  = "bearer"
)

// BearerKind is the one kind of bearer token: the CLI, on behalf of the person.
const BearerKind = "cli"

// PMBearerKind is the PM's limited bearer token: only the routes of authweb.SessionOrAnyBearer
// accept it.
const PMBearerKind = "pm"

// AgentBearerKind is the bearer token of an agent working for a person: exactly the pm scopes.
const AgentBearerKind = "agent"

const (
	tokenBytes       = 32 // session token, CSRF token and bearer secret: 256 bits
	bearerIDBytes    = 8
	maxBearerLength  = 256
	invalidNameKey   = "(invalid username)"
	enrollmentIssuer = "Underswell"
)

// KeyLoader returns the 32-byte TOTP encryption key.
type KeyLoader func() ([]byte, error)

// FileKey is the loader production uses: the key file outside the repository (a Docker secret).
// Tests use it too, on a random file in t.TempDir().
func FileKey(path string) KeyLoader { return func() ([]byte, error) { return LoadKeyFile(path) } }

// Config is the composition of the auth service. Every field is required.
type Config struct {
	Store Store
	Key   KeyLoader
	// Clock gives the time for TOTP steps and sign-in challenges. Session and token lifetimes use the
	// database clock.
	Clock func() time.Time
}

// Service is the auth component.
type Service struct {
	store  Store
	sealer *Sealer
	clock  func() time.Time
	// decoyHash is verified for an unknown username, so it costs what a wrong password costs.
	decoyHash string
	// decoyDigest stands in for an unknown bearer id.
	decoyDigest [sha256.Size]byte
	// verify and compare are fields so that a test can observe them.
	verify  func(encoded string, password []byte) bool
	compare func(x, y []byte) int
	// pending holds the sign-in challenges, in memory only.
	pending challenges
	// linkUse lets one use of a link's key be hashed and stored at a time; hashing bounds the hashes of all keys.
	linkUse turns
	hashing chan struct{}
	// hash is a field too, so that it can be observed.
	hash func(password []byte) (string, error)
}

// New builds the service. A nil store, key loader or clock is refused (a nil port is a failing
// composition, not a TODO), and so is a key that cannot be loaded.
func New(c Config) (*Service, error) {
	switch {
	case c.Store == nil || (reflect.ValueOf(c.Store).Kind() == reflect.Pointer && reflect.ValueOf(c.Store).IsNil()):
		return nil, errors.New("auth: nil storage port")
	case c.Key == nil:
		return nil, errors.New("auth: nil key loader")
	case c.Clock == nil:
		return nil, errors.New("auth: nil clock")
	}
	key, err := c.Key()
	if err != nil {
		return nil, fmt.Errorf("auth: %w", err)
	}
	sealer, err := NewSealer(key)
	if err != nil {
		return nil, fmt.Errorf("auth: %w", err)
	}
	decoy, err := HashPassword(randomBytes(tokenBytes))
	if err != nil {
		return nil, fmt.Errorf("auth: decoy hash: %w", err)
	}
	return &Service{
		store: c.Store, sealer: sealer, clock: c.Clock, decoyHash: decoy,
		decoyDigest: sha256.Sum256(randomBytes(tokenBytes)),
		verify:      VerifyPassword, compare: subtle.ConstantTimeCompare,
		hash: HashPassword, hashing: make(chan struct{}, linkHashes),
	}, nil
}

// Enrollment is the result of creating the first account. URI holds the TOTP secret: it is shown
// once, on the host command's output, and never logged.
type Enrollment struct{ AccountID, Username, URI string }

// AccountsExist reports whether any account exists (the setup wizard).
func (s *Service) AccountsExist(ctx context.Context) (bool, error) { return s.store.AccountsExist(ctx) }

// CreateFirstAccount creates the one first account with a new TOTP secret.
func (s *Service) CreateFirstAccount(ctx context.Context, username string, password []byte) (Enrollment, error) {
	return s.createFirst(ctx, username, password, false, false)
}

// CreateFirstAccountWithoutTOTP creates the one first account with TOTP off: a sealed secret is
// stored, never shown, and URI is empty.
func (s *Service) CreateFirstAccountWithoutTOTP(ctx context.Context, username string, password []byte) (Enrollment, error) {
	return s.createFirst(ctx, username, password, true, false)
}

// CreateFirstAccountOnPage is CreateFirstAccountWithoutTOTP for the setup page: the account and the line that it
// was made are stored together.
func (s *Service) CreateFirstAccountOnPage(ctx context.Context, username string, password []byte) (Enrollment, error) {
	return s.createFirst(ctx, username, password, true, true)
}

func (s *Service) createFirst(ctx context.Context, username string, password []byte, off, onPage bool) (Enrollment, error) {
	if err := ValidateUsername(username); err != nil {
		return Enrollment{}, err
	}
	if err := ValidatePassword(password); err != nil {
		return Enrollment{}, err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return Enrollment{}, err
	}
	id := newUUID()
	secret := randomBytes(TOTPSecretSize)
	sealed, err := s.sealer.Seal(id, secret)
	if err != nil {
		return Enrollment{}, err
	}
	if err := s.store.CreateFirstAccount(ctx, authstate.NewAccount{ID: id, Username: username, PasswordHash: hash, TOTPSealed: sealed, TOTPOff: off, OnPage: onPage}); err != nil {
		return Enrollment{}, err
	}
	if off {
		return Enrollment{AccountID: id, Username: username}, nil
	}
	return Enrollment{AccountID: id, Username: username, URI: enrollmentURI(username, secret)}, nil
}

func enrollmentURI(username string, secret []byte) string {
	q := url.Values{}
	q.Set("secret", base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret))
	q.Set("issuer", enrollmentIssuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", "6")
	q.Set("period", "30")
	return "otpauth://totp/" + enrollmentIssuer + ":" + username + "?" + q.Encode()
}

// SignedIn is a new session: the token goes in the cookie, the CSRF token to the page.
type SignedIn struct {
	Token, CSRF, Username string
	// Unopened says why no session was opened when a link's work is already stored.
	Unopened error
}

// SignIn checks the limit, the password and the TOTP code, and opens a new session with a new,
// server-generated token. source is the connection's IP, never a header.
func (s *Service) SignIn(ctx context.Context, username string, password []byte, code, source string) (SignedIn, error) {
	first, err := s.firstFactor(ctx, username, password, source)
	if err != nil {
		return SignedIn{}, err
	}
	if err := s.secondFactor(ctx, first.account, code); err != nil {
		return SignedIn{}, err
	}
	return s.openSession(ctx, first.account, first.slot)
}

// Principal is an authenticated caller. CSRF is set only for a browser session; TokenID only for a
// bearer token. First is set only for a browser session of the first account. IdleExpires,
// AbsoluteExpires and TOTP are set only for a browser session.
type Principal struct {
	AccountID, Username, Via, CSRF, TokenID, Kind string
	First                                         bool
	IdleExpires, AbsoluteExpires                  time.Time
	TOTP                                          bool
	// session is the digest of the session token, set by Session: what asks for a token from the console.
	session string
}

// Person says that p is a live account's browser session: what may change the installation's settings (design of people,
// section 5). A removed account has no session and no token; a token is never a person here.
func (p Principal) Person() bool { return p.Via == ViaSession && p.AccountID != "" }

// Session authenticates a session token. It only reads: no GET writes.
func (s *Service) Session(ctx context.Context, token string) (Principal, error) {
	if token == "" {
		return Principal{}, ErrUnauthenticated
	}
	r, err := s.store.LiveSession(ctx, digest(token))
	if errors.Is(err, authstate.ErrNoSession) {
		return Principal{}, ErrUnauthenticated
	}
	if err != nil {
		return Principal{}, err
	}
	return Principal{AccountID: r.AccountID, Username: r.Username, Via: ViaSession, CSRF: r.CSRF, First: r.First,
		IdleExpires: r.IdleExpires, AbsoluteExpires: r.AbsoluteExpires, TOTP: r.TOTP, session: string(digest(token))}, nil
}

// CSRFMatches compares a received CSRF token with the session's, in constant time.
func CSRFMatches(p Principal, received string) bool {
	return p.Via == ViaSession && p.CSRF != "" && subtle.ConstantTimeCompare([]byte(p.CSRF), []byte(received)) == 1
}

// Activity renews the last activity of a live session. An expired or revoked session is not
// revived.
func (s *Service) Activity(ctx context.Context, token string) error {
	return s.sessionWrite(ctx, token, s.store.RenewSession)
}

// SignOut revokes the session.
func (s *Service) SignOut(ctx context.Context, token string) error {
	return s.sessionWrite(ctx, token, s.store.RevokeSession)
}

func (s *Service) sessionWrite(ctx context.Context, token string, write func(context.Context, []byte) (bool, error)) error {
	if token == "" {
		return ErrUnauthenticated
	}
	done, err := write(ctx, digest(token))
	if err != nil {
		return err
	}
	if !done {
		return ErrUnauthenticated
	}
	return nil
}

// Issued is a new bearer token. Token is shown once and never stored.
type Issued struct {
	ID, Token, Kind string
	Expires         time.Time
}

// Mint issues a bearer token for the account of a browser session, living ttl (at most authstate.MaxBearerTTL).
func (s *Service) Mint(ctx context.Context, p Principal, ttl time.Duration) (Issued, error) {
	if p.Via != ViaSession {
		return Issued{}, ErrNeedsSession
	}
	var session []byte
	if p.session != "" {
		session = []byte(p.session)
	}
	return s.issue(ctx, p.AccountID, BearerKind, ttl, session)
}

// MintPM issues a pm bearer token for the named account, living ttl (at most authstate.MaxBearerTTL). Only
// uw-auth mint-pm-token calls it, without a session.
func (s *Service) MintPM(ctx context.Context, username string, ttl time.Duration) (Issued, error) {
	return s.mintFor(ctx, username, PMBearerKind, ttl)
}

// MintAgent issues an agent bearer token for the named account, living ttl (at most
// authstate.MaxBearerTTL). Only uw-auth mint-agent-token calls it, without a session.
func (s *Service) MintAgent(ctx context.Context, username string, ttl time.Duration) (Issued, error) {
	return s.mintFor(ctx, username, AgentBearerKind, ttl)
}

// MintOwner issues a cli bearer token for the named account, living ttl (at most
// authstate.MaxBearerTTL). Only uw-auth mint-owner-token calls it, without a session.
func (s *Service) MintOwner(ctx context.Context, username string, ttl time.Duration) (Issued, error) {
	return s.mintFor(ctx, username, BearerKind, ttl)
}

// mintFor issues a token of kind for the named account, without a session.
func (s *Service) mintFor(ctx context.Context, username, kind string, ttl time.Duration) (Issued, error) {
	if err := authstate.ValidateBearerTTL(ttl); err != nil {
		return Issued{}, err
	}
	a, err := s.store.AccountByUsername(ctx, username)
	if err != nil {
		return Issued{}, err
	}
	return s.issue(ctx, a.ID, kind, ttl, nil)
}

// issue is the one path that makes a token, both kinds.
func (s *Service) issue(ctx context.Context, accountID, kind string, ttl time.Duration, session []byte) (Issued, error) {
	if err := authstate.ValidateBearerTTL(ttl); err != nil {
		return Issued{}, err
	}
	id := hex.EncodeToString(randomBytes(bearerIDBytes))
	secret := randomToken()
	expires, err := s.store.CreateBearer(ctx, authstate.NewBearer{ID: id, AccountID: accountID, Kind: kind, SecretDigest: digest(secret), TTL: ttl, SessionDigest: session})
	if errors.Is(err, authstate.ErrAccountChanged) || errors.Is(err, authstate.ErrNoSession) {
		return Issued{}, ErrUnauthenticated
	}
	if err != nil {
		return Issued{}, err
	}
	return Issued{ID: id, Token: id + "." + secret, Kind: kind, Expires: expires}, nil
}

// Revoke revokes a bearer token of the session's account. A bearer cannot revoke, not even itself.
func (s *Service) Revoke(ctx context.Context, p Principal, id string) error {
	if p.Via != ViaSession {
		return ErrNeedsSession
	}
	done, err := s.store.RevokeBearer(ctx, p.AccountID, id)
	if err != nil {
		return err
	}
	if !done {
		return ErrUnknownToken
	}
	return nil
}

// Bearer authenticates "<id>.<secret>". An unknown id is compared against a decoy, so it costs
// what a wrong secret costs. It only reads, and never renews a browser session.
func (s *Service) Bearer(ctx context.Context, token string) (Principal, error) {
	id, secret, ok := strings.Cut(token, ".")
	if !ok || len(token) > maxBearerLength || len(id) != 2*bearerIDBytes || !isLowerHex(id) {
		return Principal{}, ErrUnauthenticated
	}
	stored := s.decoyDigest[:]
	r, err := s.store.LiveBearer(ctx, id)
	switch {
	case err == nil:
		stored = r.SecretDigest
	case !errors.Is(err, authstate.ErrNoBearer):
		return Principal{}, err
	}
	matches := s.compare(digest(secret), stored) == 1
	if !matches || err != nil || (r.Kind != BearerKind && r.Kind != PMBearerKind && r.Kind != AgentBearerKind) {
		return Principal{}, ErrUnauthenticated
	}
	return Principal{AccountID: r.AccountID, Username: r.Username, Via: ViaBearer, TokenID: id, Kind: r.Kind}, nil
}

func isLowerHex(s string) bool {
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func digest(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func randomToken() string { return base64.RawURLEncoding.EncodeToString(randomBytes(tokenBytes)) }

// randomBytes reads from crypto/rand, which never fails on Linux (Go 1.24+: it aborts the
// process rather than return an error).
func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}

// NewID is a new id for a row whose maker is not the service, as the machine's password link.
func NewID() string { return newUUID() }

// newUUID is a random (version 4) UUID: the account id, made here because it is the additional
// data of the TOTP seal before the row exists.
func newUUID() string {
	b := randomBytes(16)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
