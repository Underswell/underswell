package wizard

import (
	"crypto/rand"
	"io"
	"slices"
	"sync"
	"time"

	"underswell/internal/onekey"
)

// Refusals are the installer's closed reasons for a registration it did not apply.
var Refusals = []string{"name_refused", "folder_refused", "folder_unmountable", "not_work_tree", "not_top_folder", "no_branch",

	"branch_refused", "no_commit", "tracked_check", "other_project", "volume_exists", "seed_failed", "other"}

// Request is the one pending registration.
type Request struct {
	ID     string
	Name   string
	Folder string
}

// State is what the wizard holds in memory: the code's hash and expiry, the pending registration and the last refusal.
// It is lost on a restart (recorded limit L6).
type State struct {
	mu      sync.Mutex
	hash    string
	expires time.Time
	refusal string
	// providers are the connected ones the installer named at the start; they do not change while the server runs.
	providers []string
	// pageOnly is the server of the console's page: no installer waits, so nothing is recorded or created.
	pageOnly bool
	pending  *Request
	now      func() time.Time
	random   io.Reader
}

// NewState is the state of a server started with the code's hash and expiry ("" and zero: no code) and the installer's last
// refusal ("" for none; a value outside Refusals is other).
func NewState(hash string, expires time.Time, refusal string, now func() time.Time) *State {
	if refusal != "" && !slices.Contains(Refusals, refusal) {
		refusal = "other"
	}
	return &State{hash: hash, expires: expires, refusal: refusal, now: now, random: rand.Reader}
}

// CodeStatus is none, expired (at the expiry instant already) or valid.
func (s *State) CodeStatus() string {
	switch {
	case s.hash == "":
		return "none"
	case !s.now().Before(s.expires):
		return "expired"
	}
	return "valid"
}

// Matches reports whether code is the server's setup code.
func (s *State) Matches(code string) bool { return onekey.Matches(s.hash, code) }
