package planner

import (
	"strconv"
	"strings"

	"underswell/internal/plan"
	"underswell/internal/writepaths"
)

// safeEntryItems is the advised number of paths and baseline tests of one entry: with long paths its stored input and each TDD phase
// preamble stay in their bounds (preamble_rules_size_test.go).
const safeEntryItems = 10

// PlanRules is the line of the preamble with the refusals of the plan gate that the schemas do not state and that an
// ordinary plan can meet (the close of its class): the fence, the quoted blocks, the replay, the paths, and the entries
// of one plan together.
func PlanRules() string {
	return strings.ReplaceAll(strings.Join([]string{
		"The gate also refuses a plan that breaks one of these.",
		"Open-tdd entries and quoted entries with a 'language' all use one language (open-tdd without one is go).",
		"fence.txt is 1 to " + strconv.Itoa(plan.MaxFenceBytes) + " bytes of printable ASCII, tabs and line feeds only (no accents).",
		"So 'old' and 'new' cannot hold non-ASCII or CR: quote ASCII text near the change (one line in a CRLF file) or use an open-tdd entry, never an escape for a character the file holds as itself.",
		"In task text, name such a character by code point (U+00E3).",
		"In fence.txt, even in a quoted block, write 'owner <date>-<number>' or 'owner decision <date>-<number>' only for a decision on a '- L<n>. <date>-<number>-' line of docs/decisions/ledger-*.md.",
		"A quoted entry has at least one edit, and each non-empty 'old' and 'new' also stands in its fence.txt as a whole block of lines indented by 4 spaces (an empty line is 4 spaces), with an unindented line between blocks.",
		"Its after file is exactly the _base copy, or the earlier after file, with its edits applied; _base/<path>.txt holds the exact bytes of the base commit.",
		"Each path of 'bases' is a relative file path of at most " + strconv.Itoa(writepaths.MaxEntryBytes) + " bytes (no leading or final /, no . or .. or .git part, no *) that is not, holds or lies under a path that starts a line of products/owner-paths.txt (plans/ when there is no such file).",
		"'test_paths', 'implementation' and 'expected_files' hold at most " + strconv.Itoa(writepaths.MaxEntries) + " paths each; keep one entry to " + strconv.Itoa(safeEntryItems) + " paths and baseline tests in all, so its input and prompts fit.",
		"The path in a test name (csharp: the directory) has no whitespace and no leading dot.",
		"A path that an open-tdd entry changes may be changed by a later entry only if it is open-tdd too.",
		"Write no other file in the plan directory.",
		"In an open-tdd entry of a language other than go, the file (csharp: directory) of the required test is or holds one of 'test_paths', each of 'test_paths' is a test file of that language, and no 'implementation' path is or lies under the file or directory of a named test.",
	}, " "), "'", string(rune(34)))
}
