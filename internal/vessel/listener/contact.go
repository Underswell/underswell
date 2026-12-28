package listener

import (
	"strings"
	"sync"
	"time"
)

// Contacts is the runner listener's contact board: for each runner, the time and the route of its last
// call whose runner token passed the check. It lives in memory only: nothing is written to the database,
// it is empty when the server starts (Since), and an idle runner refills it within one claim wait. The
// Core API reads it to tell an online runner.
type Contacts struct {
	now   func() time.Time
	since time.Time
	mu    sync.Mutex
	last  map[string]contact
}

type contact struct {
	at    time.Time
	route string
}

// NewContacts is an empty board on the clock now, known from now on.
func NewContacts(now func() time.Time) *Contacts {
	return &Contacts{now: now, since: now().UTC(), last: map[string]contact{}}
}

// Since is when the board started: no contact before it is known.
func (c *Contacts) Since() time.Time { return c.since }

// Last is the runner's last contact: its time and its route (hello, claim, input, heartbeat or result).
func (c *Contacts) Last(runnerID string) (time.Time, string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	k, ok := c.last[runnerID]
	return k.at, k.route, ok
}

// note records a call of the runner on the route pattern; a nil board records nothing.
func (c *Contacts) note(runnerID, pattern string) {
	if c == nil {
		return
	}
	route := pattern[strings.LastIndex(pattern, "/")+1:]
	if strings.HasSuffix(pattern, "/inputs/{name}") {
		route = "input"
	}
	at := c.now().UTC()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.last[runnerID] = contact{at: at, route: route}
}
