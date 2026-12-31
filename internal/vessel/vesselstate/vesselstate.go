// Package vesselstate is the contract between the UW Vessel storage adapters and their callers: the
// refusals the runner listener and the API answer with, and the runner token record. It holds no
// logic and imports nothing of the server.
package vesselstate

import (
	"errors"
	"fmt"
	"time"
)

var (
	// ErrNotFound: no such job, execution or input, or one this runner does not hold.
	ErrNotFound = errors.New("vessel: not found")
	// ErrConflict: the execution is settled otherwise (another digest, withdrawn or abandoned).
	ErrConflict = errors.New("vessel: settled otherwise")
	// ErrAlready: a person asked for what is so already, and nothing was changed.
	ErrAlready = fmt.Errorf("already so: %w", ErrConflict)
	// ErrInvalid: a delivery whose result or artifacts do not match the execution.
	ErrInvalid = errors.New("vessel: the delivery does not match the execution")
	// ErrNoToken: no live runner token with this id for an unretired runner.
	ErrNoToken = errors.New("vessel: no live runner token")
)

// Token is a live runner token: its runner, the sha256 of its secret and its expiry.
type Token struct {
	RunnerID     string
	SecretDigest []byte
	ExpiresAt    time.Time
}

// Runner is one registration as uw-auth list-runners prints it.
type Runner struct {
	ID, Name, RegisteredBy string
	CreatedAt              time.Time
	Retired                bool
	LiveTokens             int
}
