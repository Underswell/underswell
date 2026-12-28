package tdd

import "strconv"

// "ng test" takes no --update word, and the snapshot counts do not show every write: with test.update "new" a snapshot
// file is rewritten, or queued and written after a retry, with every count zero (measured). The driver adds a reporter
// of its own that records the mode Vitest runs in, beside the report; only "none" passes.

// observerModeFile is where the reporter records the mode.
func observerModeFile(report string) string { return report + ".mode" }

// observerModeReporter is the reporter's module: it writes the effective snapshot mode when Vitest starts.
func observerModeReporter(file string) []byte {
	nl := string(rune(10))
	return []byte("import { writeFileSync } from " + strconv.Quote("node:fs") + nl +
		"export default class {" + nl +
		"  onInit(ctx) { writeFileSync(" + strconv.Quote(file) + ", JSON.stringify({ mode: ctx.config.snapshotOptions.updateSnapshot })) }" + nl +
		"}" + nl)
}
