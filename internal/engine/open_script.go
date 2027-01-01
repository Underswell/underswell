package engine

import (
	"bytes"
	"io"
	"strings"
	"time"

	"underswell/internal/copilotrun"
	"underswell/internal/opencoderun"
	"underswell/internal/streamwatch"
)

// restLimit is the time for stopping the model's CLI and reading what is left of its stream.
var restLimit = 30 * time.Second

// turnEndScript is the end of the script of a turn's identity, in the place of scriptEnd: when the CLI ends, by
// itself or stopped, the rest of its stream is passed on to the last byte and the script ends by itself.
const turnEndScript = `pid=$(tmux list-panes -t uw -F '#{pane_pid}' 2>/dev/null) || pid=
sent=0
pass() {
  size=$(wc -c < /tmp/out/stream.jsonl)
  [ "$size" -gt "$sent" ] || return 0
  tail -c +$((sent+1)) /tmp/out/stream.jsonl | head -c $((size-sent)) > /tmp/out/piece || return 0
  cat /tmp/out/piece || return 0
  sent=$((sent+$(wc -c < /tmp/out/piece)))
}
while [ ! -s /tmp/out/exit ] && [ -n "$pid" ] && kill -s 0 -- "-$pid" 2>/dev/null; do pass; sleep 0.2; done
pass
cat /tmp/out/stderr.txt >&2
[ -s /tmp/out/exit ] || { echo "uw: the tmux session ended without an exit code" >&2; exit 125; }
exit "$(cat /tmp/out/exit)"
`

// stopScript stops the CLI alone, with every process of its group; the identity's own script goes on.
const stopScript = `mkdir -p /tmp/out && : > /tmp/out/stop
[ -e /tmp/out/stream.jsonl ] || { echo ` + notStarted + `; exit 0; }
pid=$(tmux list-panes -t uw -F '#{pane_pid}' 2>/dev/null) || exit 0
kill -s KILL -- "-$pid" 2>/dev/null || :
`

const notStarted = "uw-not-started"

// turnScript is an identity's script made a turn's. A stop that finds no tmux session yet has left its mark,
// which is looked at inside the session, before the model starts.
func turnScript(script string) string {
	const run = "cat > /tmp/run.sh <<'UW_RUN_EOF'\n"
	script = strings.Replace(script, run, run+"[ ! -e /tmp/out/stop ] || { echo 137 > /tmp/out/exit; exit 0; }\n", 1)
	return strings.Replace(script, scriptEnd, turnEndScript, 1)
}

// openTurn is what an attempt that is a turn of a project has.
type openTurn struct {
	joined    string // the project's container of the turn, "" for an attempt of a task
	turn      bool   // a turn of a project, not an attempt of a task
	unchecked error  // why the end of its stream was not read
}

// wholeLines passes a stream on in whole lines. A last piece with no line end goes on too, unless drop says
// that the turn was cut: the cut made it, or ended says that the follower ended badly. One over the event's limit goes on, to be refused.
type wholeLines struct {
	r         io.Reader
	drop      func() bool
	ended     func() error // asked at the stream's end, before the last piece is given
	lost      error        // why the follower did not give the whole stream
	held, out []byte
	err       error
}

func (w *wholeLines) Read(p []byte) (int, error) {
	buf := make([]byte, 32*1024)
	for len(w.out) == 0 {
		if w.err != nil {
			return 0, w.err
		}
		n, err := w.r.Read(buf)
		at := len(w.held)
		w.held = append(w.held, buf[:n]...)
		if i := bytes.LastIndexByte(buf[:n], '\n'); i >= 0 {
			w.out, w.held = w.held[:at+i+1], bytes.Clone(w.held[at+i+1:])
		} else if len(w.held) > streamwatch.MaxEvent {
			w.out, w.held = w.held, nil
		}
		if err != nil {
			if err == io.EOF {
				w.lost = w.ended()
			}
			if w.lost == nil && !w.drop() {
				w.out = append(w.out, w.held...)
			}
			w.held, w.err = nil, err
		}
	}
	n := copy(p, w.out)
	w.out = w.out[n:]
	return n, nil
}

// setupEnded says whether the identity's setup wrote its last record: the model is started after it.
func setupEnded(runtime, stderr string) bool {
	marker := MCPConfigMarker
	if runtime == "opencode" {
		marker = opencoderun.MarkerPaths // after the key: the turn's own records end the setup
	}
	if runtime == "copilot" { // the last line of its setup script
		marker = copilotrun.MarkerToken
	}
	return strings.Contains(stderr, marker)
}
