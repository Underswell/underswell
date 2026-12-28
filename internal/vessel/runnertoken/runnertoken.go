// Package runnertoken checks a runner's bearer on the runner listener: the shape of internal/auth
// (<16 hex>.<base64url 32 bytes>) looked up in the runner token table only. An unknown id is
// compared against a decoy, so it costs what a wrong secret costs.
package runnertoken

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"strings"
	"time"

	"underswell/internal/vessel/vesselstate"
)

// ErrUnauthenticated is every refusal: no token, a malformed one, an unknown id or a wrong secret.
var ErrUnauthenticated = errors.New("vessel: not a live runner token")

// Store reads a live runner token by id (storage.AuthStore, on uw_auth).
type Store interface {
	LiveRunnerToken(ctx context.Context, id string) (vesselstate.Token, error)
}

// Runner is an authenticated runner: its id, the token's id and the token's expiry.
type Runner struct {
	RunnerID, TokenID string
	ExpiresAt         time.Time
}

// Checker checks runner bearers against its store.
type Checker struct {
	store Store
	decoy [sha256.Size]byte
}

// New is a checker over store with a fresh random decoy digest.
func New(store Store) (*Checker, error) {
	c := &Checker{store: store}
	if _, err := rand.Read(c.decoy[:]); err != nil {
		return nil, err
	}
	return c, nil
}

// Check authenticates "<id>.<secret>".
func (c *Checker) Check(ctx context.Context, token string) (Runner, error) {
	id, secret, ok := strings.Cut(token, ".")
	if !ok || len(token) > 256 || len(id) != 16 || strings.Trim(id, "0123456789abcdef") != "" || secret == "" {
		return Runner{}, ErrUnauthenticated
	}
	stored := c.decoy[:]
	t, err := c.store.LiveRunnerToken(ctx, id)
	switch {
	case err == nil:
		stored = t.SecretDigest
	case !errors.Is(err, vesselstate.ErrNoToken):
		return Runner{}, err
	}
	sum := sha256.Sum256([]byte(secret))
	if subtle.ConstantTimeCompare(sum[:], stored) != 1 || err != nil {
		return Runner{}, ErrUnauthenticated
	}
	return Runner{RunnerID: t.RunnerID, TokenID: id, ExpiresAt: t.ExpiresAt}, nil
}
