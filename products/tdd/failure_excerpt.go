package tdd

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
)

// Excerpt is a failed run's failure_excerpt and failure_excerpt_truncated.
type Excerpt struct {
	Text      string
	Truncated bool // selected text was left out
}

// failedRun reports whether r keeps an excerpt: exit code not 0, a timeout, truncation, a failing test or package, or
// the no-space owner limit. A passing run keeps nothing new.
func failedRun(r Result) bool {
	return r.ExitCode != 0 || r.TimedOut || r.Truncated || len(r.Failed) > 0 || len(r.FailedPackages) > 0 ||
		slices.Contains(r.OwnerLimits, OwnerLimitNoSpace)
}

// failureExcerpt is a failed run's excerpt from its kept go test -json stream (every profile writes one) and stderr,
// escaped, in sections: each failing test's own output but frames, under "--- FAIL: <name>"; the lines no test owns
// but "ok" and "?"; the end of stderr; only when all are empty, the end of all output. Data only: no gate reads it.
func failureExcerpt(stdout, stderr []byte, failed []string) Excerpt {
	own := map[string]*strings.Builder{}
	for _, name := range failed {
		own[name] = &strings.Builder{}
	}
	var all strings.Builder
	for _, line := range bytes.Split(stdout, []byte("\n")) {
		var ev event
		if len(line) == 0 {
			continue
		}
		if line[0] != '{' || json.Unmarshal(line, &ev) != nil {
			all.Write(line)
			all.WriteByte('\n')
			continue
		}
		if ev.Action == "output" || ev.Action == "build-output" {
			all.WriteString(ev.Output)
		}
		if b := own[ev.Package+"."+ev.Test]; b != nil && ev.Test != "" && ev.Action == "output" && ev.OutputType != "frame" {
			b.WriteString(ev.Output)
		}
	}
	var x Excerpt
	var text strings.Builder
	add := func(header, body string, n int, tail bool) {
		body = strings.TrimRight(escapeExcerpt(body), "\n")
		if strings.TrimSpace(body) == "" {
			return
		}
		cut := false
		if tail {
			body, cut = excerptTail(body, n)
		} else {
			body, cut = excerptHead(body, n)
		}
		x.Truncated = x.Truncated || cut
		text.WriteString(escapeExcerpt(header) + "\n" + body + "\n")
	}
	for _, name := range failed {
		add("--- FAIL: "+name, own[name].String(), failureSectionBytes, false)
	}
	var lines []string
	for _, l := range untested(stdout) {
		if !strings.HasPrefix(l, "ok ") && !strings.HasPrefix(l, "ok\t") && !strings.HasPrefix(l, "? ") && !strings.HasPrefix(l, "?\t") {
			lines = append(lines, l)
		}
	}
	add("output no test owns:", strings.Join(lines, "\n"), failureSectionBytes, false)
	add("standard error (end):", string(stderr), failureSectionBytes, true)
	if text.Len() == 0 {
		add("output (end):", all.String(), FailureExcerptBytes-len("output (end):\n\n"), true)
	}
	var cut bool
	x.Text, cut = excerptHead(text.String(), FailureExcerptBytes)
	x.Truncated = x.Truncated || cut
	return x
}
