package openrun

import (
	"fmt"
	"os"
	"strings"
	"sync"
)

// capped is the log file of a run; when it has grown to twice keep only the newest keep bytes stay.
type capped struct {
	mu                  sync.Mutex
	path                string
	f                   *os.File
	size, dropped, keep int64
}

// Write never fails: a log that cannot be written (a full disk) must not stop the command.
func (c *capped) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n, _ := c.f.Write(p)
	c.size += int64(n)
	if c.size > 2*c.keep {
		newest := make([]byte, c.keep)
		m, _ := c.f.ReadAt(newest, c.size-c.keep)
		if c.f.Truncate(0) == nil {
			c.dropped += c.size - int64(m)
			m, _ = c.f.Write(newest[:m])
			c.size = int64(m)
		}
	}
	return len(p), nil
}

// output is what the run wrote since the last answer: all of it, or its beginning and its end.
func (r *run) output() string {
	c := r.log
	c.mu.Lock()
	defer c.mu.Unlock()
	from, size, gone := max(r.shown-c.dropped, 0), c.size, ""
	if lost := c.dropped - r.shown; lost > 0 {
		gone = fmt.Sprintf("[%d bytes of older output are no longer kept]\n", lost)
	}
	r.shown = c.dropped + size
	at := func(off, n int64) string {
		b := make([]byte, n)
		m, _ := c.f.ReadAt(b, off)
		// Control bytes are left to the file: each would take six bytes of the answer.
		return strings.Map(func(c rune) rune {
			if c < ' ' && c != '\n' && c != '\t' && c != '\r' {
				return '?'
			}
			return c
		}, strings.ToValidUTF8(string(b[:m]), "?"))
	}
	switch {
	case size == from:
		return gone + "(no new output)"
	case size-from <= head+tail:
		return gone + at(from, size-from)
	}
	return gone + at(from, head) + fmt.Sprintf("\n[... %d bytes left out; see %s ...]\n", size-from-head-tail, c.path) + at(size-tail, tail)
}
