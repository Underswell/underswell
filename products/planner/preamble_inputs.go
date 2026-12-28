package planner

import (
	"reflect"
	"strings"

	"underswell/products/tdd"
)

// MaxPreambleBytes bounds the Planner's preamble. The TDD phase preambles keep tdd.MaxPreambleBytes; the Planner also
// states the closed field list of the two inputs an entry carries, a test name form for each language and the other
// refusals of the plan gate, so its bound is larger. With an instruction of at most 4096 bytes the prompt stays well
// under the engine's 16 KiB.
const MaxPreambleBytes = 10752

// InputSchema is the part of the Planner's preamble that states the closed field list of an entry's input.json: the
// plan gate decodes it strictly, an open-tdd entry's with tdd.DecodeAnyInput (tdd.Input) and a quoted entry's with
// tdd.DecodeQuotedInput (tdd.ExpectedFiles, plus the language of a lander), and the agent is never shown either. The
// keys are read from those structs, so a field added to one reaches the preamble; preamble_inputs_rules_test.go refuses
// a key that has no description here. Two lines: the open-tdd entry's, then the quoted entry's. The text holds no task
// value.
func InputSchema() string {
	apos := func(s string) string { return strings.ReplaceAll(s, "'", string(rune(34))) }
	open, quoted := inputKeys(reflect.TypeOf(tdd.Input{})), append(inputKeys(reflect.TypeOf(tdd.ExpectedFiles{})), inputLanguageKey)
	return strings.Join([]string{
		apos("For an open-tdd entry, <label>/input.json is one JSON object whose only keys are "+keyList(open)+"; every key but the last is required. No other key is allowed (not 'implementation_paths', not 'tests'), and a key written twice is refused. In it "+keyRules(open, openRules, openLanguages())+". The keys of 'bases' of the entry are exactly the paths of 'test_paths' and 'implementation'. Example: ") + inputExample(openExample()),
		apos("For a quoted entry, <label>/input.json is one JSON object whose only keys are "+keyList(quoted)+"; every key but the last is required. No other key is allowed, and a key written twice is refused. In it "+keyRules(quoted, quotedRules, quotedLanguages())+". Example for the entry E1 above: ") + inputExample(quotedExample()),
	}, string(rune(10)))
}
