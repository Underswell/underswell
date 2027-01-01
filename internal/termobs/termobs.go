// Package termobs decodes, in memory, the bounded observation of an agent's final message and
// terminal event. Both builds' probe hooks use it (internal/engine/terminal.go; production, log
// only); the production binary carries no Calls or Types (internal/guards). It makes no judgment:
// nothing it produces reaches the ledger, the evidence, a gate or a verdict.
package termobs

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// BlockStart and BlockEnd mark the observation block in the engine's process log.
const (
	BlockStart = "E2E-TERMINAL"
	BlockEnd   = "E2E-TERMINAL-END"
)

// The bounds.
const (
	MaxMessage    = 8 << 10  // the last ordinary message, its end kept
	MaxTerminal   = 2 << 10  // the terminal projection, encoded
	MaxStopReason = 512      // an explicit stop reason
	MaxEncoded    = 32 << 10 // the encoded observation
	maxSubtype    = 128      // a terminal subtype; the projection's other fields are fixed
)

// The honest states, as printed.
const (
	Complete         = "complete"
	NotProvided      = "not provided by the CLI"
	Unavailable      = "unavailable: the capture is incomplete"
	Omitted          = "omitted: not shown safe"
	TruncatedMark    = " [truncated]"
	MessagePresent   = "present"
	MessageTruncated = "truncated: its end kept"
	MessageOmitted   = "omitted: not shown safe"
	MessageNone      = "none observed"
	TerminalNone     = "none observed"
	TerminalSeen     = "last observed"
	FlushUnknown     = "a one-shot read cannot tell whether every byte was flushed"
)

// Codes is the closed list of reasons a capture is incomplete. "malformed input" is a line that
// could not be decoded; every read cause has priority over it.
var Codes = []string{"input cap", "deadline", "cancelled", "docker error", "no container", "no log", MalformedInput}

// MalformedInput is the code of a capture with at least one line that could not be decoded.
const MalformedInput = "malformed input"

// Terminal is the projection of the last observed terminal event: allowlisted fields only.
type Terminal struct {
	Type    string `json:"type"`
	Subtype string `json:"subtype,omitempty"`
	IsError *bool  `json:"is_error,omitempty"`
}

// Observation is one attempt's bounded observation.
type Observation struct {
	Attempt        string    `json:"attempt"`
	Runtime        string    `json:"runtime"`
	Coverage       string    `json:"coverage"`
	LastMessage    string    `json:"last_message,omitempty"`
	Message        string    `json:"message"`
	Terminal       *Terminal `json:"last_observed_terminal_event,omitempty"`
	TerminalState  string    `json:"terminal"`
	StopReason     string    `json:"stop_reason"`
	Flush          string    `json:"flush"`
	MalformedLines int       `json:"malformed_lines,omitempty"`
}

// Decoder reads one runtime's stdout lines. It keeps only the last ordinary message, the last
// terminal event's projection and its explicit stop reason, replacing earlier ones.
type Decoder struct {
	runtime   string
	msg       string
	msgState  string
	term      *Terminal
	reason    string
	hasReason bool
	malformed int
}

// NewDecoder returns a decoder for "claude" or "codex".
func NewDecoder(runtime string) (*Decoder, error) {
	if runtime != "claude" && runtime != "codex" && runtime != "opencode" && runtime != "copilot" {
		return nil, fmt.Errorf("termobs: unknown runtime %q", runtime)
	}
	return &Decoder{runtime: runtime, msgState: MessageNone}, nil
}

// event holds the allowlisted fields of both runtimes' lines; nothing else is decoded.
type event struct {
	Type       string  `json:"type"`
	Subtype    *string `json:"subtype"`
	IsError    *bool   `json:"is_error"`
	StopReason *string `json:"stop_reason"`
	Message    *struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	} `json:"message"`
	Item *struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"item"`
}

// Line decodes one stdout line.
func (d *Decoder) Line(line []byte) {
	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		return
	}
	if d.runtime == "opencode" {
		d.opencode(line)
		return
	}
	if d.runtime == "copilot" {
		d.copilot(line)
		return
	}
	var ev event
	if err := json.Unmarshal(line, &ev); err != nil {
		d.malformed++
		return
	}
	if d.runtime == "claude" {
		d.claude(ev)
		return
	}
	d.codex(ev)
}

// claude: the ordinary text blocks of an assistant message, and the "result" event, whose
// top-level stop_reason is the pin's explicit stop reason (pinned by this package's schema fixtures).
func (d *Decoder) claude(ev event) {
	switch ev.Type {
	case "assistant":
		if ev.Message == nil {
			return
		}
		var texts []string
		for _, c := range ev.Message.Content {
			if c.Type == "text" {
				texts = append(texts, c.Text)
			}
		}
		if len(texts) > 0 {
			d.message(strings.Join(texts, "\n"))
		}
	case "result":
		t := &Terminal{Type: ev.Type, IsError: ev.IsError}
		if ev.Subtype != nil {
			t.Subtype = *ev.Subtype
		}
		d.terminal(t, ev.StopReason)
	}
}

// codex: a completed agent_message item, and the last turn.completed, turn.failed or error event;
// the 0.167.0 pin supplies no stop-reason field (pinned by this package's schema fixtures).
func (d *Decoder) codex(ev event) {
	switch ev.Type {
	case "item.completed":
		if ev.Item != nil && ev.Item.Type == "agent_message" {
			d.message(ev.Item.Text)
		}
	case "turn.completed", "turn.failed", "error":
		d.terminal(&Terminal{Type: ev.Type}, nil)
	}
}

// message replaces the last message: an unsafe one is omitted, never replaced by an earlier one.
func (d *Decoder) message(s string) {
	if !safe(s) {
		d.msg, d.msgState = "", MessageOmitted
		return
	}
	d.msg, d.msgState = s, MessagePresent
	if len(s) > MaxMessage {
		d.msg, d.msgState = keepEnd(s, MaxMessage), MessageTruncated
	}
}

func (d *Decoder) terminal(t *Terminal, reason *string) {
	if !safe(t.Subtype) {
		t.Subtype = Omitted
	} else if len(t.Subtype) > maxSubtype {
		t.Subtype = keepStart(t.Subtype, maxSubtype) + TruncatedMark
	}
	d.term, d.hasReason, d.reason = t, reason != nil, ""
	switch {
	case reason == nil:
	case !safe(*reason):
		d.reason = Omitted
	case len(*reason) > MaxStopReason:
		d.reason = keepStart(*reason, MaxStopReason-len(TruncatedMark)) + TruncatedMark // the marker counts
	default:
		d.reason = *reason
	}
}

// Observation returns the attempt's observation; incomplete is "" for a complete read or one of
// Codes; any other code is printed as "unlisted". A complete read with a malformed line is
// incomplete with MalformedInput.
func (d *Decoder) Observation(attempt, incomplete string) Observation {
	o := Observation{Attempt: attempt, Runtime: d.runtime, Coverage: Complete, LastMessage: d.msg, Message: d.msgState,
		Terminal: d.term, TerminalState: TerminalNone, StopReason: NotProvided, Flush: FlushUnknown, MalformedLines: d.malformed}
	if d.term != nil {
		o.TerminalState = TerminalSeen
	}
	if d.hasReason {
		o.StopReason = d.reason
	}
	if incomplete == "" && d.malformed > 0 {
		incomplete = MalformedInput
	}
	if incomplete != "" {
		code := "unlisted"
		for _, c := range Codes {
			if c == incomplete {
				code = c
			}
		}
		o.Coverage, o.StopReason = "incomplete: "+code, Unavailable
	}
	return o
}

// Encode returns the observation as one JSON line of at most MaxEncoded bytes: the message is
// shortened further, its end kept, until the escaped encoding fits.
func (o Observation) Encode() []byte {
	for {
		b, err := json.Marshal(o)
		if err == nil && len(b) <= MaxEncoded {
			return b
		}
		if o.LastMessage == "" {
			return []byte(`{"attempt":` + quote(o.Attempt) + `,"coverage":"encoding failed"}`)
		}
		o.LastMessage, o.Message = keepEnd(o.LastMessage, len(o.LastMessage)/2), MessageTruncated
	}
}

func quote(s string) string { b, _ := json.Marshal(s); return string(b) }

// credential markers and long opaque runs: a text that matches cannot be shown safe. Conservative
// on purpose: it omits more than it must.
var unsafeText = regexp.MustCompile(`(?i)sk-[a-z0-9_-]{4,}|bearer\s+\S|-----begin|akia[0-9a-z]{12,}|gh[pousr]_[0-9a-z]{8,}|github_pat_|xox[abposr]-|aiza[0-9a-z_-]{12,}|[a-z0-9_+/=-]{32,}`)

// safe is valid UTF-8 without control characters other than tab and newline, and without a
// credential marker.
func safe(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return false
		}
	}
	return !unsafeText.MatchString(s)
}

// keepEnd returns at most n bytes of s's end, cut on a rune boundary.
func keepEnd(s string, n int) string {
	if len(s) <= n {
		return s
	}
	i := len(s) - n
	for i < len(s) && !utf8.RuneStart(s[i]) {
		i++
	}
	return s[i:]
}

// keepStart returns at most n bytes of s's start, cut on a rune boundary.
func keepStart(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
