package openimage

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"time"
)

// "Running" and "green" are said by Underswell only: from a new container of one frozen image, and again after
// that container was stopped and started.

const checkFile = "/uw/check.json"

// TestRun is one command of test_all with what could be counted.
type TestRun struct {
	Outcome
	Counts   Counts
	Failures []string `json:",omitempty"` // the failed tests by name, when a report told them
}

// Report is the result of a check. Steps are services, install, build and start; Again the services and the
// start after the stop.
type Report struct {
	Image        string // the image that was checked
	Steps, Again []Outcome
	Tests        []TestRun
	New          string   `json:",omitempty"` // see NewFilesNote
	One          *TestRun `json:",omitempty"` // test_one, run once with the example
	Unproved     string   `json:",omitempty"` // "", or what is not proved: all of it after OneTestNote
}

func allZero(steps []Outcome) bool {
	return !slices.ContainsFunc(steps, func(o Outcome) bool { return o.Exit != 0 })
}

// Runs: everything came up, both times. A project with nothing to start runs when it installs and builds; one
// with no service, install, build or start runs only when its tests end well. A check can fail it, never prove it.
func (r Report) Runs() bool {
	if !slices.ContainsFunc(r.Steps, func(o Outcome) bool { return !strings.HasPrefix(o.Name, "check-") }) &&
		(len(r.Tests) == 0 || slices.ContainsFunc(r.Tests, func(t TestRun) bool { return t.Exit != 0 })) {
		return false
	}
	return allZero(r.Steps) && allZero(r.Again)
}

// Green: there are tests, every command of them ended with zero, and none that was counted failed.
func (r Report) Green() bool {
	return len(r.Tests) > 0 && !slices.ContainsFunc(r.Tests, func(t TestRun) bool { return t.Exit != 0 || t.Counts.Failed > 0 })
}

// failedOutput is the most that a report's words carry of the failed commands' output: the agent's next turn has
// them.
const failedOutput = 8 << 10

// NoInstall is a step that ran nothing: its Exit is never shown.
func NoInstall() Outcome {
	return Outcome{Name: "install", Exit: -1, Output: "this project runs on another machine and /uw/project.json has no " +
		"install command, and Underswell needs it to bring each change to the other machine. Prepare it again: underswell project say NAME " +
		`"add the install command that copies the project to that machine"`}
}

// apart sets the lines after the first of a project's text apart: what is said to a user is read by the first words of
// its lines, and none of these may be taken for Underswell's, the agent's or the user's.
func apart(text string) string { return strings.ReplaceAll(text, "\n", "\n    ") }

// String is the report in lines: every command and its exit code, the end of the output of those that failed, set
// apart, the test counts.
func (r Report) String() string {
	all := slices.Concat(r.Steps, r.Again)
	for _, t := range r.Tests {
		all = append(all, t.Outcome)
	}
	if r.One != nil {
		all = append(all, r.One.Outcome)
	}
	failed := 0
	for _, o := range all {
		if o.Exit != 0 {
			failed++
		}
	}
	s := &strings.Builder{}
	line := func(when string, o Outcome) {
		if o.Cmd == "" {
			fmt.Fprintln(s, when+o.Name+": "+apart(o.Output))
			return
		}
		fmt.Fprintf(s, "%s%s: %s (exit %d)\n", when, o.Name, apart(o.Cmd), o.Exit)
		if o.Ended {
			fmt.Fprintf(s, "%s: %s\n", o.Name, endedNote)
		}
		if o.Older {
			fmt.Fprintf(s, "%s: %s\n", o.Name, OlderNote)
		}
		if o.Exit != 0 {
			out := apart(o.Output)
			if share := failedOutput / failed; len(out) > share {
				out = strings.TrimLeft(strings.ToValidUTF8(out[len(out)-share:], ""), " ")
			}
			fmt.Fprintln(s, "    "+out)
		}
	}
	for _, o := range r.Steps {
		line("", o)
	}
	for _, o := range r.Again {
		line("after a restart, ", o)
	}
	for _, t := range r.Tests {
		line("tests, ", t.Outcome)
		if t.Counts.Read {
			fmt.Fprintln(s, apart(t.Counts.String()))
		}
	}
	if r.One != nil {
		line("one test, ", r.One.Outcome)
	}
	for _, note := range []string{r.Unproved, r.New} {
		if note != "" {
			fmt.Fprintln(s, apart(note)) // it can hold the name of a file, with any character
		}
	}
	return s.String()
}

// Check runs the whole of /uw/project.json on the frozen image, writes the result into a new image of the
// project, and marks that one as the project's when the project runs. It returns the new image's digest.
// Failing tests stop nothing. An error means that Underswell could not run the check.
func (d Docker) Check(ctx context.Context, project, image string, l Limits, cut []string) (r Report, digest string, err error) {
	c, err := d.Commands(ctx, image)
	if err != nil {
		return r, "", err
	}
	out, err := d.run(ctx, nil, InspectArgs([]string{image})...)
	if err != nil {
		return r, "", err
	}
	found, err := d.machine(&c, out)
	if err != nil {
		return r, "", err
	}
	frozen := Image{ID: image, Real: found.Real}
	if l.Ready == 0 {
		l.Ready = 10 * time.Minute
	}
	l.Keep = true
	container := d.name("check-" + project)
	_, cut, err = d.open(ctx, frozen, container, c, l, cut)
	if err != nil {
		return r, "", err
	}
	defer d.Kill(context.WithoutCancel(ctx), container)
	d.prepare(ctx, container, c.User)
	r.New = d.newSince(ctx, container, c.Output) // before any command here writes a file
	r.Steps = d.services(ctx, container, c, l.Ready)
	if c.Host != "" && len(c.Install) == 0 { // the judge refuses it at every change
		r.Steps = append(r.Steps, NoInstall())
	}
	for _, list := range []struct {
		name string
		cmds []string
	}{{"install", c.Install}, {"build", c.Build}} {
		for _, cmd := range list.cmds {
			r.Steps = append(r.Steps, d.command(ctx, container, c.User, list.name, cmd, l.Command))
		}
	}
	if !allZero(r.Steps) {
		l.Ready = min(l.Ready, time.Minute) // something before it failed: a start that comes up at all does so soon
	}
	older := d.older(ctx, container, c) // only here: after the restart below it is this check's own that may answer
	r.Steps = append(r.Steps, mark(d.app(ctx, container, c, l), older)...)
	r.Steps = append(r.Steps, d.checks(ctx, container, c, l, r.Steps)...)
	for _, cmd := range c.TestAll {
		// A build tool that finds its last reports runs nothing ("up to date"). This container is thrown away.
		if err = d.forgetReports(ctx, container, c.Report, nil); err != nil {
			return r, "", err
		}
		// Only reports that this command wrote are counted, never one that the image already held.
		t, _ := d.test(ctx, container, c, "test", cmd, l.Command)
		if n := t.Counts; d.Say != nil && n.Read {
			d.Say("  tests: " + n.String())
		} else if d.Say != nil && t.Exit == 0 {
			d.Say("  tests: ended well, but nothing shows how many ran")
		}
		r.Tests = append(r.Tests, t)
	}
	// What did not come up once is not tried again.
	if allZero(r.Steps) && (len(c.Services) > 0 || len(c.Starts) > 0) {
		if _, err = d.run(ctx, nil, "stop", container); err == nil {
			_, err = d.run(ctx, nil, "start", container)
		}
		if err == nil {
			err = d.Isolate(ctx, container, cut) // the routes went with the old network
		}
		if err != nil {
			return r, "", err
		}
		d.prepare(ctx, container, c.User)
		r.Again = d.services(ctx, container, c, l.Ready)
		r.Again = append(r.Again, d.app(ctx, container, c, l)...)
		r.Again = append(r.Again, d.checks(ctx, container, c, l, r.Again)...)
	}
	if c.TestOne != "" || c.ByFile != nil { // last: it may clean what a start needs
		if r.One, r.Unproved, err = d.proveOne(ctx, container, c, l.Command); err != nil {
			return r, "", err
		}
	}
	if r.Again == nil && len(c.TestAll) > 0 && !strings.HasPrefix(r.Unproved, OneTestNote) {
		// As in every task, after the tests. Only told: a check that cannot run twice is no reason to refuse a project.
		for _, o := range d.checks(ctx, container, c, l, r.Steps) {
			if o.Exit != 0 {
				r.Unproved = fmt.Sprintf("%s: %q ended with exit %d. Tasks run it after test_all too: let it make what it needs", CheckLostNote, o.Cmd, o.Exit)
				break
			}
		}
	}
	if note := hidden(c); note != "" { // first, so that the agent is sent back for it
		r.Unproved = strings.TrimSpace(fmt.Sprintln(note) + r.Unproved)
	}
	r.Image = image
	digest, err = d.record(ctx, project, image, r)
	return r, digest, err
}

// PipeNote begins the line on pipes that can hide a failure.
const PipeNote = "a command with a pipe is not proved"

// hidden is that line, or "". A quoted "|" counts too: what is asked is harmless.
func hidden(c Commands) string {
	var found []string
	for _, cmd := range slices.Concat([]string{c.TestOne}, slices.Sorted(maps.Values(c.ByFile)), c.TestAll) {
		if strings.Contains(strings.ReplaceAll(cmd, "||", ""), "|") && !strings.Contains(cmd, "pipefail") {
			found = append(found, cmd)
		}
	}
	if found == nil {
		return ""
	}
	return fmt.Sprintf("%s: its pipe can hide a failure, so begin the command with `set -o pipefail;`: %q", PipeNote, found)
}

// listed is how many failed names of the one run the report keeps.
const listed = 100

// CheckLostNote begins the line on a check that passes only before the tests.
const CheckLostNote = "a check fails after test_all"

// OneTestNote begins the line on an example that the check did not prove.
const OneTestNote = "test_one is not proved"

// proveOne runs test_one once with the example of project.json and says what is missing, "" when it is proved.
func (d Docker) proveOne(ctx context.Context, container string, c Commands, limit time.Duration) (*TestRun, string, error) {
	not := func(format string, a ...any) string { return OneTestNote + ": " + fmt.Sprintf(format, a...) }
	if len(c.Example) != 2 { // ParseCommands leaves no empty word in the list
		return nil, not(`project.json has no "example":["file","name"] of one test that passes`), nil
	}
	if d.unwritten(ctx, container, c.Example[0], c.Example[1]) {
		return nil, not("%q does not have %q: name one that passes as its file writes it, as a task will", c.Example[0], c.Example[1]), nil
	}
	one := c.OneFor(c.Example[0])
	if one == "" {
		return nil, not("test_one has no command for %q", c.Example[0]), nil
	}
	if err := d.forgetReports(ctx, container, c.Report, nil); err != nil {
		return nil, "", err
	}
	t, cases := d.test(ctx, container, c, "test-one", OneTest(one, c.Example[0], c.Example[1]), limit)
	// A filter that runs all of them gives a second long list, and the report must stay one that can be read.
	// Nothing is judged by this one, unlike the lists of the whole run.
	// Up to four more stay: their names can be shorter than the line that would stand for them.
	if more := len(t.Failures) - listed; more > 4 {
		t.Failures = append(t.Failures[:listed], fmt.Sprintf("and %d more", more))
	}
	switch {
	case t.Exit != 0:
		return &t, not("the command ended with exit %d", t.Exit), nil
	case c.Report != "" && len(cases) == 0:
		return &t, not("the command wrote no report with a test in it at %q", c.Report), nil
	case c.Report != "" && Shows(cases, c.Example[0], c.Example[1]) != "passed":
		return &t, not("its report does not show the test %q as passed", c.Example[1]), nil
	}
	var rest []string // the keys whose command the example did not run
	for _, key := range slices.Sorted(maps.Keys(c.ByFile)) {
		if c.ByFile[key] != one {
			rest = append(rest, key)
		}
	}
	if len(rest) > 0 {
		return &t, fmt.Sprintf("of test_one, the commands for %q are not proved: the example runs another", rest), nil
	}
	return &t, "", nil
}

// record makes the image that is image and the report, also in the conversation, without anything that the
// check's container did.
func (d Docker) record(ctx context.Context, project, image string, r Report) (string, error) {
	data, err := json.Marshal(r)
	if err != nil {
		return "", err
	}
	talk, err := d.run(ctx, nil, "run", "--rm", "--network=none", "--entrypoint=sh", image, "-c", readTalk)
	if err != nil { // all of it is read: an image without what was said would lose it
		return "", err
	}
	var file bytes.Buffer
	w := tar.NewWriter(&file)
	for name, data := range map[string][]byte{checkFile: data, talkFile: []byte(marked(talk) + TalkEntry(UnderswellsRepeat, "\n"+r.String()))} {
		w.WriteHeader(&tar.Header{Name: path.Base(name), Mode: 0o666, Size: int64(len(data))})
		w.Write(data)
	}
	w.Close()
	container := d.name("record-" + project)
	if err := d.Clear(ctx, container); err != nil {
		return "", err
	}
	if _, err := d.run(ctx, nil, "create", "--name="+container, image); err != nil {
		return "", err
	}
	defer d.Kill(context.WithoutCancel(ctx), container)
	if _, err := d.run(ctx, &file, "cp", "-", container+":/uw"); err != nil {
		return "", err
	}
	same, err := d.sameAs(ctx, image)
	if err != nil {
		return "", err
	}
	digest, err := d.commit(ctx, container, project, image, same)
	if err == nil && r.Runs() {
		err = d.MarkPassed(ctx, project, digest)
	}
	return digest, err
}

// Proved says whether the image's check passed and everything that it started was seen to come up by that start. A
// report that is there and cannot be read proves nothing.
func (d Docker) Proved(ctx context.Context, image Image) bool {
	if !image.Passed || image.Checked == "" {
		return image.Passed
	}
	older := func(o Outcome) bool { return o.Older }
	r := d.checked(ctx, image)
	return r != nil && r.Runs() && !slices.ContainsFunc(r.Steps, older) && !slices.ContainsFunc(r.Again, older)
}

// checked is the report that record wrote into image, and no other file of that name.
func (d Docker) checked(ctx context.Context, image Image) *Report {
	if image.Checked == "" {
		return nil
	}
	out, err := d.most(oneReport).run(ctx, nil, "run", "--rm", "--network=none", "--entrypoint=cat", image.ID, checkFile)
	r := &Report{}
	if err != nil || json.Unmarshal([]byte(out), r) != nil || r.Image != image.Checked {
		return nil
	}
	return r
}
