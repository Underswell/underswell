package planner

import (
	"strconv"
	"strings"

	"underswell/internal/plan"
)

// PlanSchema is the part of the Planner's preamble that states the closed field list of plan.json, the value of each
// key, the files of an entry and one example (ISSUE-PLANSCHEMA, validated issue): the internal/plan decoder refuses an
// unknown key, and the agent is never shown the plan format. The text names the keys by the structs of internal/plan;
// preamble_keys_test.go checks it against them and preamble_example_test.go decodes its example with the real decoder.
// Every task value is encoded for its place: Go-quoted in the prose, written by encoding/json in the example (class
// C37). The note, its digest and the base commit are written once each, in the example only (round 3, E1: every input
// the decoder accepts must give a preamble within MaxPreambleBytes).
func PlanSchema(base string, in Input) string {
	dir := "plans/" + in.Plan + "/"
	apos := func(s string) string { return strings.ReplaceAll(s, "'", string(rune(34))) }
	return strings.Join([]string{
		apos("plan.json is one JSON object with exactly these keys: 'version', 'note', 'note_sha256', 'base' and 'entries'. The key 'lane' is also read; leave it out. No other key is allowed (not 'id', not 'plan'), and a key written twice is refused."),
		apos("Each entry of 'entries' is an object with exactly these keys: 'label', 'kind', 'waits_for', 'bases' and 'edits'. The key 'after' is also read; leave it out. Each element of 'edits' is an object with exactly these keys: 'path', 'old' and 'new'."),
		apos("Copy 'version', 'note', 'note_sha256' and 'base' from the example below: you cannot compute them. The plan has 1 to " + strconv.Itoa(plan.MaxEntries) + " entries. For each entry: 'label' is unique in the plan and matches [A-Za-z0-9-]{1,32}; 'kind' is 'quoted' or 'open-tdd'; 'waits_for' is '' for the first entry and the label of the entry before it for every other; 'bases' has one key for each path the entry changes, with the value 'derived'; 'edits' lists the changes of a quoted entry ('old' '' writes the file 'new', any other 'old' is text found once in the file and replaced by 'new') and is [] for an open-tdd entry."),
		apos("Each entry has, in ") + proseValue(dir) + apos(", <label>/fence.txt and <label>/input.json. Only a quoted entry has, for each path it changes, <label>/after/<path>.txt (the whole file after the entry): an after file for an open-tdd entry is refused. Example plan.json, one line, one quoted entry that writes a new file: ") + exampleText(base, in),
	}, string(rune(10)))
}
