package openimage

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Counts are the tests of one command. Read is false when neither a report nor a known summary line told them,
// and then the exit code alone judges.
type Counts struct {
	Total, Failed, Skipped int
	Read                   bool
	Cut                    bool `json:",omitempty"` // the report at the place that project.json names cannot be read to its end
	Short                  bool `json:",omitempty"` // it ends before its end
	Elsewhere              bool `json:",omitempty"` // read at another place than the one that project.json names
	Unfit                  bool `json:",omitempty"` // a suite declares totals that its own cases do not have
	Untold                 bool `json:",omitempty"` // the count may not hold all that the reports tell
}

// String says the counts in words.
func (c Counts) String() string {
	switch {
	case !c.Read:
		return "not counted"
	case c.Total == 0:
		return "no test ran (0 tests)"
	case c.Skipped >= c.Total:
		return fmt.Sprintf("all %d tests were skipped, none ran", c.Total)
	}
	return fmt.Sprintf("%d tests, %d failed, %d skipped", c.Total, c.Failed, c.Skipped)
}

var (
	ansi = regexp.MustCompile("\x1b\\[[0-9;]*m")
	// The summary lines of the common runners: pytest, jest, vitest, mocha, cargo, Maven, PHPUnit, dotnet, RSpec.
	// Each match of a line's pattern names the numbers on it.
	summaryLine = regexp.MustCompile(`^(=+ .* in [0-9.]+s|\s*Tests:? |\s*\d+ (passing|failing|pending)|test result:|(\[[A-Z]+\] )?Tests run:|OK \(\d+ test|(Passed|Failed)!|\d+ (examples|runs), )`)
	number      = regexp.MustCompile(`(\d+) (passed|passing|failed|failing|errors?|skipped|pending|ignored|total|tests?\b|examples|runs\b)|(Tests run|Tests|Failures|Errors|Skipped|Passed|Failed|Total):\s+(\d+)(?:[,.]|\s*$| -)|(\d+) (failures?)`)
)

// declared is the total of cases, as a suite of a report and some summary lines name it.
const declared = "tests"

// summary adds up the summary lines of an output.
func summary(output string) (c Counts) {
	for _, line := range strings.Split(ansi.ReplaceAllString(output, ""), "\n") {
		if !summaryLine.MatchString(line) || strings.Contains(line, "Time elapsed") {
			continue // Maven's line of one class is in its total
		}
		n := map[string]int{}
		for _, m := range number.FindAllStringSubmatch(line, -1) {
			key, value := m[2]+m[3]+m[6], m[1]+m[4]+m[5]
			v, _ := strconv.Atoi(value)
			n[strings.ToLower(key)] += v
		}
		failed := n["failed"] + n["failing"] + n["failures"] + n["failure"] + n["error"] + n["errors"]
		skipped := n["skipped"] + n["pending"] + n["ignored"]
		total := max(n["total"], n["tests run"], n[declared], n["test"], n["examples"], n["runs"], n["passed"]+n["passing"]+failed+skipped)
		c = Counts{Total: c.Total + total, Failed: c.Failed + failed, Skipped: c.Skipped + skipped, Read: c.Read || len(n) > 0 || strings.Contains(line, "no tests ran")}
	}
	return c
}

// Case is one test of a JUnit report.
type Case struct {
	Class, Name     string
	File, Suite     string // what else the report says of where it is
	Failed, Skipped bool
	Retried         bool // the report says that it was run again
}

// ID is the name by which a failure is remembered.
func (c Case) ID() string {
	if c.Class == "" {
		return c.Name
	}
	return c.Class + "." + c.Name
}

// cases reads the cases of one JUnit report. whole is false when it cannot be read to its end.
func cases(data string) (all []Case, whole bool) {
	d, suite := xmlDecoder(data), ""
	for {
		t, err := d.Token()
		if err != nil {
			return all, err == io.EOF
		}
		if e, ok := t.(xml.StartElement); ok {
			switch e.Name.Local {
			case "testsuite":
				for _, a := range e.Attr {
					if a.Name.Local == "name" {
						suite = a.Value
					}
				}
			case "testcase":
				c := Case{Suite: suite}
				for _, a := range e.Attr {
					switch a.Name.Local {
					case "classname":
						c.Class = a.Value
					case "name":
						c.Name = a.Value
					case "file":
						c.File = a.Value
					case "status", "result": // GoogleTest's words for a test that did not run
						c.Skipped = c.Skipped || slices.Contains([]string{"notrun", "disabled", "suppressed", "skipped"}, a.Value)
					}
				}
				all = append(all, c)
			case "failure", "error":
				if len(all) > 0 {
					all[len(all)-1].Failed = true
				}
			case "flakyFailure", "flakyError", "rerunFailure", "rerunError":
				if len(all) > 0 {
					all[len(all)-1].Retried = true
				}
			case "skipped":
				if len(all) > 0 {
					all[len(all)-1].Skipped = true
				}
			}
		}
	}
}

// tally counts cases. A report with no case is counted by its caller as read, with zero tests.
func tally(all []Case) (c Counts) {
	for _, t := range all {
		c.Total, c.Read = c.Total+1, true
		if t.Failed {
			c.Failed++
		}
		if t.Skipped {
			c.Skipped++
		}
	}
	return c
}

// short says that the XML text ends before its end. Another reading error does not say that.
func short(data string) bool {
	for d := xmlDecoder(data); ; {
		if _, err := d.Token(); err != nil {
			var bad *xml.SyntaxError
			return errors.As(err, &bad) && strings.HasPrefix(bad.Msg, "unexpected EOF")
		}
	}
}

// junit counts the cases of a JUnit report. whole is false when it cannot be read to its end.
func junit(data string) (c Counts, whole bool) {
	all, whole := cases(data)
	c = tally(all)
	c.Read = c.Read || strings.Contains(data, "<testsuite")
	return c, whole
}

// tellable says that a report's root is a report's, and that it tells of no failure that its cases do not hold.
func tellable(data string) bool {
	d, seen := xmlDecoder(data), false
	for {
		t, err := d.Token()
		e, ok := t.(xml.StartElement)
		switch local := e.Name.Local; {
		case err != nil:
			return true
		case ok && local == "testcase":
			seen = true
			if slices.ContainsFunc(e.Attr, func(a xml.Attr) bool { return a.Name.Local == "status" && (a.Value == "failed" || a.Value == "error") }) {
				return false
			}
		case ok && !seen && (local == "failure" || local == "error"):
			return false
		}
	}
}

// test runs one command of the project's tests or checks. Only reports that it wrote are counted, never one
// that the image already held.
func (d Docker) test(ctx context.Context, container string, c Commands, name, cmd string, limit time.Duration) (TestRun, []Case) {
	// The wait is after the mark: what the command writes in the mark's own clock tick would not count as newer.
	d.Exec(ctx, container, "touch "+d.state()+"/log/mark; sleep 0.05")
	t := TestRun{Outcome: d.command(ctx, container, c.User, name, cmd, limit)}
	var found []Case
	t.Counts, found = d.count(ctx, container, c.Report, t.whole)
	for _, f := range found {
		if f.Failed {
			t.Failures = append(t.Failures, f.ID())
		}
	}
	return t, found
}

type reportFile struct{ name, data string }

// reportFiles are the XML and .trx files of the place that the file names (a folder, a file or a pattern, spaces
// and all), or of the whole project when it is "". read is the command that gives a file's text.
// An error: a file may have been missed.
func (d Docker) reportFiles(ctx context.Context, container, place, more, read string) (files []reportFile, err error) {
	from := `find . \( -name node_modules -o -name .git \) -prune -o`
	if place != "" { // with no IFS an unquoted word is a pattern and is never split
		from = `shopt -s nullglob globstar; IFS=; bad=; for p in $1; do find "$p"`
	}
	script := from + ` -type f \( -name '*.xml' -o -name '*.trx' \) ` + more + ` -print0`
	if place != "" {
		script += ` || bad=1; done; [ -z "$bad" ]`
	}
	// Each file once: a pattern can name a folder and the files in it too.
	script = "set -o pipefail; { " + script + `; } | sort -zu | xargs -0 -r sh -c 'for f; do printf "%s\0" "$f"; ` + read + ` "$f" | tr -d "\000"; printf "\0"; done' sh`
	out, err := d.run(ctx, nil, "exec", "--user=0:0", "--workdir="+d.dir(), container, "bash", "-c", script, "bash", place)
	for parts := strings.Split(out, "\x00"); len(parts) > 1; parts = parts[2:] {
		files = append(files, reportFile{parts[0], parts[1]})
	}
	return files, err
}

// rootName is the name of an XML text's first element, "" when there is none to be read.
func rootName(data string) string {
	d := xmlDecoder(data)
	for {
		t, err := d.Token()
		if err != nil {
			return ""
		}
		if e, ok := t.(xml.StartElement); ok {
			return e.Name.Local
		}
	}
}

func xmlDecoder(data string) *xml.Decoder {
	d := xml.NewDecoder(strings.NewReader(data))
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil } // the counted names are ASCII
	return d
}

// forgetReports removes the test reports of the named place, and no other file of it: none when no place is named,
// and none that keep names.
func (d Docker) forgetReports(ctx context.Context, container, place string, keep func(name string) bool) error {
	if place == "" {
		return nil
	}
	var names []string
	files, _ := d.reportFiles(ctx, container, place, "", "head -c 65536")
	for _, f := range files {
		if root := rootName(f.data); root == "testsuite" || root == "testsuites" || strings.HasSuffix(f.name, ".trx") {
			if keep != nil && keep(f.name) {
				continue
			}
			names = append(names, f.name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	_, err := d.run(ctx, nil, append([]string{"exec", "--user=0:0", "--workdir=" + d.dir(), container, "rm", "-f", "--"}, names...)...)
	return err
}

// count reads the report's files that are newer than the mark, or else the output's summary lines. A report that
// cannot be read to its end leaves the command not counted: a part of the tests is never told as the count.
func (d Docker) count(ctx context.Context, container, report, output string) (Counts, []Case) {
	// Where the file says, if it says one place; else wherever this command wrote a report in the project.
	places := []string{""}
	if report != "" {
		places = []string{report, ""}
	}
	for _, place := range places {
		var c Counts
		var all []Case
		files, err := d.reportFiles(ctx, container, place, "-newer "+d.state()+"/log/mark", "cat")
		for _, f := range files {
			if strings.HasSuffix(f.name, ".xml") && strings.Contains(f.data, "<testsuite") {
				one, whole := junit(f.data)
				if !whole {
					return Counts{Cut: place == report, Short: place == report && short(f.data)}, nil
				}
				c = Counts{Total: c.Total + one.Total, Failed: c.Failed + one.Failed, Skipped: c.Skipped + one.Skipped, Read: c.Read || one.Read, Unfit: c.Unfit || !agrees(f.data), Untold: c.Untold || !slices.Contains([]string{"testsuite", "testsuites"}, rootName(f.data)) || !tellable(f.data)}
				found, _ := cases(f.data)
				all = append(all, found...)
			}
		}
		c.Untold = c.Untold || err != nil
		if c.Read {
			c.Elsewhere = place != report
			if all == nil && !c.Untold {
				all = []Case{}
			}
			return c, all
		}
	}
	return summary(output), nil
}
