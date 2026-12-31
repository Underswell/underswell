package auth

import (
	"crypto/sha256"
	"sync"
	"time"

	"underswell/internal/authstate"
)

// A sign-in challenge is held in memory only (a restart ends it), bound to one account, used once,
// ends after ChallengeTTL and takes ChallengeAttempts codes at most. Only the SHA-256 of its value
// is kept; the value is never logged.
const (
	ChallengeTTL      = 5 * time.Minute
	ChallengeAttempts = 5
	// maxChallenges bounds the memory: past it, a new challenge first ends the one that ends first.
	maxChallenges = 64
)

// pending is one challenge: its account, the username and attempt of its password step, its end and
// its wrong codes.
type pending struct {
	accountID, username string
	version             int // the credential version when her password was checked
	slot                authstate.SignInSlot
	expires             time.Time
	wrong               int
}

// challenges are the pending challenges by the SHA-256 of their value. The zero value is empty.
type challenges struct {
	mu sync.Mutex
	m  map[[sha256.Size]byte]pending
}

// open adds the challenge value; it ends the ended ones and the account's older one first.
func (c *challenges) open(value string, p pending, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[[sha256.Size]byte]pending{}
	}
	for k, q := range c.m {
		if !now.Before(q.expires) || q.accountID == p.accountID {
			delete(c.m, k)
		}
	}
	for len(c.m) >= maxChallenges {
		first, at := [sha256.Size]byte{}, time.Time{}
		for k, q := range c.m {
			if at.IsZero() || q.expires.Before(at) {
				first, at = k, q.expires
			}
		}
		delete(c.m, first)
	}
	c.m[sha256.Sum256([]byte(value))] = p
}

// take removes the challenge value and returns it when it had not ended at now: one use at a time.
func (c *challenges) take(value string, now time.Time) (pending, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	k := sha256.Sum256([]byte(value))
	p, ok := c.m[k]
	delete(c.m, k)
	return p, ok && now.Before(p.expires)
}

// username is the username of the pending challenge value, or "" when there is none.
func (c *challenges) username(value string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.m[sha256.Sum256([]byte(value))].username
}

// keep puts the challenge value back after a wrong code and reports whether it stays usable: not when
// that was its last code, when it has ended, or when its account has opened a newer one meanwhile.
func (c *challenges) keep(value string, p pending, now time.Time) bool {
	p.wrong++
	if p.wrong >= ChallengeAttempts || !now.Before(p.expires) {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, q := range c.m {
		if q.accountID == p.accountID {
			return false
		}
	}
	if c.m == nil || len(c.m) >= maxChallenges {
		return false
	}
	c.m[sha256.Sum256([]byte(value))] = p
	return true
}
