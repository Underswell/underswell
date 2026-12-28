package engine

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"

	"underswell/internal/evidence"
	"underswell/internal/product"
)

// A phase whose observation fails is explained by its final commit's change, for a product whose Observation has
// Explain. KindCommitChange is the entry of the product's note, {"text": ...}, recorded before the observation fails
// the attempt, so before its snapshot goes.
const (
	KindCommitChange    = "commit-change"
	SubjectCommitChange = "commit/change"
)

// changeNote is the final commit's change, read for the product's Explain, and the product's note on it.
type changeNote struct {
	change product.Change
	note   func(product.Change) string
}

// changeReadPaths bounds the changed paths whose BLOCKED lines are read.
const changeReadPaths = 16

var nul, tab, newline, cr = string(rune(0)), string(rune(9)), string(rune(10)), string(rune(13))

// commentMarks are the comment openings a BLOCKED line may start with, after its indent.
var commentMarks = []string{"<!--", "//", "/*", "--", "#", ";", "*"}

// observationFacts are the facts the product's observation is given: the step, the entries so far and the tool streams.
func observationFacts(a *attempt) product.ObservationFacts {
	facts := product.ObservationFacts{Step: a.step, Records: slices.Clone(a.records)}
	for _, r := range a.toolRuns {
		facts.Runs = append(facts.Runs, product.ToolStream{Tool: r.tool.Name, Stdout: slices.Clone(r.stdout)})
	}
	return facts
}

// readChange asks the product's Explain, before the teardown, whether the observation will fail; if so it reads the
// final commit's change in the worktree and keeps it, with the product's note, for recordObservation.
func (e *Engine) readChange(ctx context.Context, a *attempt) {
	o := a.prod.Observation
	if o == nil || o.Explain == nil || a.snapshot == nil || a.sb == nil {
		return
	}
	note, ok := o.Explain(observationFacts(a))
	if !ok || note == nil {
		return
	}
	a.explained = &changeNote{change: e.changeOf(ctx, a), note: note}
}

// changeOf is the change: git diff names the changed paths, and git grep reads the BLOCKED lines of the first
// changeReadPaths of them at the final commit (no match is exit code 1 with no output).
func (e *Engine) changeOf(ctx context.Context, a *attempt) product.Change {
	res, err := e.cfg.Sandboxes.Exec(ctx, a.sb, "git", "diff", "--name-only", "-z", "--no-renames", a.task.BaseCommit, a.finalCommit)
	if err != nil {
		return product.Change{Problem: "the changed paths were not read: " + err.Error()}
	}
	var c product.Change
	for _, p := range strings.Split(res.Stdout, nul) {
		if p != "" {
			c.Paths = append(c.Paths, p)
		}
	}
	if len(c.Paths) == 0 {
		return c
	}
	argv := append([]string{"git", "--literal-pathspecs", "grep", "-I", "-z", "--full-name", "-e", "BLOCKED", a.finalCommit, "--"}, c.Paths[:min(len(c.Paths), changeReadPaths)]...)
	res, err = e.cfg.Sandboxes.Exec(ctx, a.sb, argv...)
	switch {
	case err == nil:
	case res.ExitCode == 1 && res.Stdout == "" && res.Stderr == "":
		return c
	default:
		c.Problem = "the BLOCKED lines were not read: " + err.Error()
		return c
	}
	for _, l := range strings.Split(res.Stdout, newline) {
		path, text, ok := strings.Cut(strings.TrimPrefix(l, a.finalCommit+":"), nul)
		if line, mark := blockedLine(text); ok && mark {
			c.Blocked = append(c.Blocked, product.Blocked{Path: path, Line: line})
		}
	}
	return c
}

// recordNote records the product's note on the change as the attempt's commit-change entry and gives its text for the
// reason. A note that is not bounded UTF-8 text, or that the ledger refuses, errors the attempt.
func (e *Engine) recordNote(ctx context.Context, a *attempt) (string, bool) {
	text := a.explained.note(a.explained.change)
	if len(text) > product.NoteBytes || !utf8.ValidString(text) {
		a.problem("observation note: %d bytes, not UTF-8 text of at most %d bytes", len(text), product.NoteBytes)
		return "", false
	}
	raw, err := json.Marshal(map[string]string{"text": text})
	var entry evidence.Entry
	if err == nil {
		entry, err = evidence.NewEntry(KindCommitChange, SubjectCommitChange, raw)
	}
	if err == nil {
		err = e.appendRecord(ctx, a, entry)
	}
	if err != nil {
		a.problem("ledger: %s %s: %v", KindCommitChange, SubjectCommitChange, err)
		return "", false
	}
	return text, true
}

// blockedLine is the line from the word BLOCKED on, when it starts with it after its indent and one comment mark.
func blockedLine(text string) (string, bool) {
	s := strings.TrimLeft(text, " "+tab)
	for _, m := range commentMarks {
		if strings.HasPrefix(s, m) {
			s = strings.TrimLeft(s[len(m):], " "+tab)
			break
		}
	}
	if !strings.HasPrefix(s, "BLOCKED") {
		return "", false
	}
	return strings.TrimRight(s, " "+tab+cr), true
}
