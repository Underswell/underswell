package tdd

import (
	"strconv"
	"strings"
)

// trxNoText says that a target's failure had no assertion text.
const trxNoText = "failed without an assertion text"

// trxLabel makes every failure text of one report a line "[<output directory>] <quoted text>", so that the witness
// changes when the text of any target changes; a missing text is a marker outside quotes.
func trxLabel(files []VitestFile, target string) {
	for _, f := range files {
		for i := range f.Cases {
			c := &f.Cases[i]
			if c.Status != "failed" {
				continue
			}
			if len(c.Failures) == 0 {
				c.Failures = []string{"[" + target + "] " + trxNoText}
				continue
			}
			for k := range c.Failures {
				c.Failures[k] = "[" + target + "] " + strconv.Quote(c.Failures[k])
			}
		}
	}
}

// trxKey is one test over several reports.
func trxKey(f VitestFile, c VitestCase) string {
	return f.Path + string(rune(0)) + strings.Join(c.Titles, string(rune(0)))
}

// trxTexted records the tests of one report, before its labels, that give an assertion text.
func trxTexted(files []VitestFile, texted map[string]bool) {
	for _, f := range files {
		for _, c := range f.Cases {
			if len(c.Failures) > 0 {
				texted[trxKey(f, c)] = true
			}
		}
	}
}

// trxUnlabel drops the failures of a test of which no report gave an assertion text: it gives no witness, as one report.
func trxUnlabel(files []VitestFile, texted map[string]bool) {
	for _, f := range files {
		for i := range f.Cases {
			c := &f.Cases[i]
			if c.Status == "failed" && !texted[trxKey(f, *c)] {
				c.Failures = nil
			}
		}
	}
}
