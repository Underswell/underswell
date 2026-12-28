package product

import (
	"encoding/json"
	"fmt"
	"slices"
)

// Brief is set by a product whose phases record what they are given (the phase input and its
// predecessor references). Before each phase's agent the engine builds it from BriefFacts alone and
// records it as one entry of Kind and Subject. The facts come from the task, the attempt's own
// entries and the settled read port; never from an agent or a prompt.
type Brief struct {
	Kind, Subject string // the ledger kind (the product's own) and subject of the entry
	// Encode turns the facts into the entry's payload. It is pure: no I/O, no clock. An error
	// errors the attempt before its agent starts.
	Encode func(BriefFacts) (json.RawMessage, error)
	// Prompt, when set, is the fixed text the engine puts before the task's instruction in the phase
	// agent's prompt, built from the same facts. It is pure: no I/O, no clock. An error errors the
	// attempt before its agent starts. Nil leaves the instruction alone. A brief with a Prompt and no
	// Kind, Subject or Encode records no entry.
	Prompt func(BriefFacts) (string, error)
}

// PromptOf is the agent's prompt: the instruction alone, byte for byte, when the preamble is
// empty; otherwise the preamble, one empty line and the instruction.
func PromptOf(preamble, instruction string) string {
	if preamble == "" {
		return instruction
	}
	return preamble + lineFeed + lineFeed + instruction
}

const lineFeed = string(rune(10))

// BriefFacts is what the engine gives a Brief: the attempt, its step (from 1) and starting commit,
// the task's input as stored (nil when it brought none), the attempt's own entries so far in the
// order they were appended, and every earlier phase of the task, settled, in order.
type BriefFacts struct {
	AttemptID    string
	Step         int
	BaseCommit   string
	Input        []byte
	Records      []Record
	Predecessors []SettledPhase
}

// EntryRef is the identity of one ledger entry of an attempt: its content digest plus its revision
// (AGENTS.md), with its attempt, kind and subject.
type EntryRef struct {
	AttemptID, Kind, Subject, Digest string
	Revision                         int
}

// Record is one ledger entry with its payload.
type Record struct {
	EntryRef
	Payload json.RawMessage
}

// VerdictRef is the identity of a settled attempt's immutable verdict: its attempt (the primary
// key), its revision (always 1, the schema's), its outcome and the digests it is bound to.
type VerdictRef struct {
	AttemptID, Outcome             string
	Revision                       int
	EvidenceDigest, SnapshotDigest string
}

// SettledPhase is one settled attempt of a task as the settled read port gives it: its ordinal,
// status and final commit, its whole ledger, and its verdict (nil while it has none).
type SettledPhase struct {
	AttemptID   string
	Ordinal     int
	Status      string
	FinalCommit string
	Records     []Record
	Verdict     *VerdictRef
}

// One is the single record of kind and subject among recs, at revision 1. None, two (a conflicting
// duplicate subject), another kind under that subject or another revision is an error: every
// reference fails closed.
func One(recs []Record, kind, subject string) (Record, error) {
	var found []Record
	for _, r := range recs {
		if r.Subject == subject {
			found = append(found, r)
		}
	}
	switch {
	case len(found) == 0:
		return Record{}, fmt.Errorf("no %s entry of subject %s", kind, subject)
	case len(found) > 1:
		return Record{}, fmt.Errorf("%d %s entries of subject %s", len(found), kind, subject)
	case found[0].Kind != kind:
		return Record{}, fmt.Errorf("the entry of subject %s is of kind %s, not %s", subject, found[0].Kind, kind)
	case found[0].Revision != 1:
		return Record{}, fmt.Errorf("the %s entry of subject %s has revision %d, not 1", kind, subject, found[0].Revision)
	}
	return found[0], nil
}

// checkBrief reports, through bad, a brief that names no kind of p (or a core kind), or lacks its
// subject or its encoder. A prompt-only brief (a Prompt and no Kind, Subject or Encode) passes.
func checkBrief(p Product, reserved []string, bad func(format string, args ...any)) {
	b := p.Brief
	if b == nil || b.Prompt != nil && b.Encode == nil && b.Kind == "" && b.Subject == "" {
		return
	}
	if slices.Contains(reserved, b.Kind) || !slices.ContainsFunc(p.Kinds, func(k Kind) bool { return k.Name == b.Kind }) {
		bad("the brief records kind %q, which the product does not register", b.Kind)
	}
	if b.Subject == "" {
		bad("the brief has no subject")
	}
	if b.Encode == nil {
		bad("the brief has no Encode")
	}
}
