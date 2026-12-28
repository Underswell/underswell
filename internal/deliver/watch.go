package deliver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// The watch's two lines that are not a delivery's state.
const (
	Missing = "missing" // the folder holds no .git now: nothing is delivered
	Failed  = "failed"  // a delivery stopped; its reason follows
)

// The watch looks at the volume's branch every WatchEvery. After a delivery that must be tried
// again the wait doubles, up to WatchSlow.
const (
	WatchEvery = 2 * time.Second
	WatchSlow  = time.Minute
)

// glance is what the volume's branch looks like without Git: the kind, size and time of its
// loose ref file and of packed-refs. It only tells that something changed; the delivery reads
// the commit itself, after the raw validation.
func glance(source, ref string) string {
	sig := ""
	for _, name := range []string{ref, "packed-refs"} {
		info, err := os.Lstat(filepath.Join(source, name))
		if err != nil {
			sig += "none;"
			continue
		}
		sig += fmt.Sprint(info.Mode(), " ", info.Size(), " ", info.ModTime().UnixNano(), ";")
	}
	return sig
}

// attempt is one delivery as the watch's line. settled is false when it must be tried again:
// the folder is missing or the delivery failed. A kept branch is settled: only a new landing
// or underswell project deliver looks at it again.
func attempt(ps Paths, ref string, env []string) (line string, settled bool) {
	res, err := Deliver(context.Background(), ps, ref, env)
	switch {
	case errors.Is(err, ErrMissing):
		return Missing, false
	case err != nil:
		return Failed + " " + err.Error(), false
	}
	return res.Line(), true
}

// Watch is uw-deliver --watch, the composition's delivery service: it delivers once, then
// each time the volume's branch changes, and writes one line per change of what it has to
// say. pause waits and answers false when the program must end; a delivery that has started
// is never cut.
func Watch(ps Paths, ref string, env []string, out io.Writer, pause func(time.Duration) bool) {
	seen, said, wait := "", "", WatchEvery
	for {
		if now := glance(ps.Source, ref); now != seen {
			line, settled := attempt(ps, ref, env)
			if line != said {
				fmt.Fprintln(out, line)
				said = line
			}
			if settled {
				seen, wait = now, WatchEvery
			} else if wait *= 2; wait > WatchSlow {
				wait = WatchSlow
			}
		}
		if !pause(wait) {
			return
		}
	}
}
