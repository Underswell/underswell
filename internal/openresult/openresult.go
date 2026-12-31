// Package openresult is what the judge of an open project says about one run (open mode, cut 2): the types only, read
// by the program in the container and by the server.
package openresult

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// IsOpenInput says whether raw is a task input of the open workflow: the product's own reading of it, here so that
// the install command, which imports no product, reads stored inputs the same way.
func IsOpenInput(raw []byte) bool {
	var in struct{ Language string }
	return json.Unmarshal(raw, &in) == nil && in.Language == "open"
}

var goName = regexp.MustCompile(`^[^\s.][^\s]*\.Test[^\s]*$`)

// GoNamed says whether raw names its case in a way that a release before OPEN_NAMES=yes takes for a Go name, as many
// folders of .NET projects make it: that release reads no open input with such a name, and does not start on one.
func GoNamed(raw []byte) bool {
	var in struct {
		Name string `json:"required_test"`
	}
	return json.Unmarshal(raw, &in) == nil && goName.MatchString(in.Name)
}

type Test struct{ File, Name string } // "file::name"; Parse splits at the first "::"

type Run struct {
	Cmd                     string
	Exit                    int
	Seconds                 float64
	Output                  string // the last 4000 bytes
	Passed, Failed, Skipped int
	Counted                 bool
	FailedNames             []string
} // Counted false: no numbers; names only from a report

// End is how the run ended, by its status alone: only runs that end alike are compared. A status that equals the
// number of failures counted is a runner's own way to end with that number.
func (r Run) End() string {
	switch {
	case r.Counted && r.Exit == r.Failed || r.Exit >= 0 && r.Exit < 124:
		return "ended"
	case r.Exit >= 125 && r.Exit <= 127:
		return "no program"
	case r.Exit < 0 || r.Exit == 124 || r.Exit == 137 || r.Exit == 143:
		return "stopped"
	}
	return fmt.Sprint("status ", r.Exit)
}

// Label names a run that failed without the name of a test.
func (r Run) Label() string { return fmt.Sprintf("%s (exit %d)", r.Cmd, r.Exit) }

// Narrower says why the run then is no measure for now, whatever failed in it; "": it is one.
func Narrower(then, now Run) string {
	ran, runs := then.Passed+then.Failed, now.Passed+now.Failed
	switch {
	case then.End() != now.End():
		return fmt.Sprintf("%s: it ended with status %d before and with %d now; only runs that end alike are compared", now.Cmd, then.Exit, now.Exit)
	case then.Exit == 0 && now.Exit != 0:
		return fmt.Sprintf("%s: it ended with 0 before and with %d now", now.Cmd, now.Exit)
	case then.Counted && !now.Counted:
		return fmt.Sprintf("%s: %d tests ran before, none is counted now", now.Cmd, ran)
	case runs < ran:
		return fmt.Sprintf("%s: %d tests ran before, %d now", now.Cmd, ran, runs)
	}
	return ""
}

// Worse says why the earlier run then does not excuse what fails in now; "": it does.
func Worse(then, now Run) string {
	if why := Narrower(then, now); why != "" || now.Failed <= then.Failed {
		return why
	}
	if !then.Counted {
		return fmt.Sprintf("%s: how many failed before is not known, %d fail now", now.Cmd, now.Failed)
	}
	return fmt.Sprintf("%s: %d failed before, %d fail now", now.Cmd, then.Failed, now.Failed)
}

// Uncompared is the note of a result whose Broken was never run at the earlier commit: nothing says that the
// change broke it. A note, because an earlier release reads no result with a new field.
const Uncompared = "not compared with the earlier commit: this project runs on another machine"

// NoCase is the note of a run before the change whose command ended with 0 and showed no case: the status 127 is then
// the judge's own, not one of the command. A note for the same reason.
const NoCase = "the command ended with 0 and no report shows that a case ran"

// Proof is what the judge counted of how much a run can prove. A result without it is not known.
type Proof struct {
	// NotBuilt: before the change the command ended by itself, no case passed or was skipped, and the output points at
	// a line of the new case's own file. That text comes from the project: it never stands for a pass.
	NotBuilt             bool
	Suites, Checks, Left int  // the commands of the whole run, of its two kinds, and how many of both were not run
	LeftChecks           int  `json:",omitempty"` // how many of Left are checks
	Unfit                bool `json:",omitempty"` // a report declares totals that its cases do not have
	// Named is what a report of this run, at the place that project.json names, tells of the case by name: "failed",
	// "passed", "ambiguous" (it may be another one) or "". Reported counts the suites counted from such a report.
	Named    string
	Reported int
	Retried  bool // a report says that a case was run again
}

type Result struct {
	Test                         Test
	Phase                        string // "red" or "green"
	Setup                        []Run  // services, install, build; the first failure ends the list
	One                          Run
	Seen                         string   // Seen: "failed", "passed", "skipped" (every case of One that fits the name, with the change) or "" (none of these)
	All                          []Run    // test_all then checks; empty in "red"
	Before, Flaky, Broken, Notes []string // failed before too; a failure of the first run that the second did not confirm (a name, or a command and its status); new failures; sentences for the user
	Proof                        *Proof   `json:",omitempty"`
	Whole                        *Whole   `json:",omitempty"`
}

// Whole is kept, with the change, where the command for one case ended with 1 to 123 and showed no case of the asked name,
// while the whole suite passed: how many cases passed there.
type Whole struct {
	Cases int
}

// Parse splits "file::name" at the first "::", for a name in Rust, pytest or Ruby may hold more of them; ok
// is false unless both parts are there.
func Parse(s string) (Test, bool) {
	i := strings.Index(s, "::")
	if i <= 0 || i+2 >= len(s) {
		return Test{}, false
	}
	return Test{File: s[:i], Name: s[i+2:]}, true
}
