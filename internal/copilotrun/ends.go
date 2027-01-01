package copilotrun

import (
	"encoding/json"
	"slices"

	"underswell/internal/streamwatch"
)

type resultLine struct {
	SessionID string `json:"sessionId"`
	Exit      *int   `json:"exitCode"`
}

// result takes the program's last line.
func (w *watcher) result(line []byte) *streamwatch.Violation {
	var r resultLine
	if json.Unmarshal(line, &r) != nil || r.Exit == nil {
		return stop("unparseable-event", line, "the result has no exit code")
	}
	if w.session != "" && r.SessionID != w.session {
		return stop("session-changed", line, "the result is of another session")
	}
	w.exit = r.Exit
	return nil
}

// end judges the launcher's line: only here is there a result.
func (w *watcher) end(line []byte) *streamwatch.Violation {
	var e endLine
	if json.Unmarshal(line, &e) != nil {
		return stop("unparseable-event", line, "the launcher's line is not as written")
	}
	if w.exit == nil && e.Exit == 0 {
		return stop("event-after-end", line, "the launcher ended before the program's result")
	}
	w.ended = true
	told := len(e.Answered) > 0 && e.Named >= w.answers &&
		!slices.ContainsFunc(e.Answered, func(n string) bool { return !modelName.MatchString(n) })
	if w.model != "auto" && slices.ContainsFunc(e.Answered, func(n string) bool { return n != w.model }) {
		return stop("model-changed", line, w.model+" was asked and another model answered: the turn does not count")
	}
	w.v.Model = ""
	if told {
		w.v.Model = "copilot/" + e.Answered[len(e.Answered)-1]
	}
	usage := map[string]any{"answered": e.Answered}
	for k, n := range e.Usage {
		usage[k] = n
	}
	if e.CreditsKnown {
		usage["credits"] = e.Credits
	}
	u, _ := json.Marshal(usage) // strings and numbers only: no error
	res := &streamwatch.Result{Subtype: "result", NumTurns: w.answers, Usage: u}
	fail := func(sentence string) { res.IsError, res.Subtype = true, sentence }
	switch {
	case w.failure != nil:
		fail(errorWhy(w.model, w.failure.Type, w.failure.Message).En)
	case e.Exit != 0 || w.exit == nil || *w.exit != 0:
		fail(whyFailed.En)
	case w.session == "" || !w.v.Started:
		fail(whyNoStart.En)
	case w.answers == 0:
		fail(whyNoAnswer.En)
	case !told:
		fail(whyUntold.En)
	case w.open():
		fail(whyOpen.En)
	}
	w.v.Result = res
	return nil
}
