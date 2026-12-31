// Package openjudge runs the commands of /uw/project.json on one commit of an open project, inside its
// container, and says what it saw. It decides no gate: it names what failed before, what failed only once and
// what fails now.
package openjudge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"underswell/internal/openimage"
	"underswell/internal/openlay"
	"underswell/internal/openresult"
)

// Judge is one run: of the red phase (the new test alone) or the green one. Base is the commit before the change;
// without it (the verifier) no command is run on that commit.
type Judge struct {
	Dirs        openlay.Dirs
	Test        openresult.Test
	Phase, Base string
	On          string // the image's LabelOn: the machine the commands run on by SSH; "": the container
	Say         func(string)

	d    openimage.Docker
	c    openimage.Commands
	stop func() // ends the application that is running

	installed []string // the install commands that ran, for the change brought a dependency file

	silent bool // the last test command ended with 0 and wrote no report
	empty  bool // it ended with 0 and showed no case: the status is not its own
	// unshown: the command for one case wrote a report that can be read and counted, and no case of it could be the asked one.
	unshown bool
}

// The files whose change means that the installed dependencies may be old.
var dependencies = regexp.MustCompile(`^(package(-lock)?\.json|yarn\.lock|pnpm-lock\.yaml|bun\.lockb?|composer\.(json|lock)|requirements.*\.txt|pyproject\.toml|poetry\.lock|uv\.lock|Pipfile(\.lock)?|setup\.py|go\.(mod|sum)|Cargo\.(toml|lock)|pom\.xml|(build|settings)\.gradle(\.kts)?|gradle\.properties|.*\.(cs|fs|vb)proj|.*\.sln|packages\.lock\.json|Gemfile(\.lock)?)$`)

// seen says what the reports of one test tell of the new test by name, from the cases of the test (openimage.Matching):
// "failed", else "passed", else "skipped", else "". Where the test's own file has cases and none is it, no "passed".
func seen(all []openimage.Case, t openresult.Test) string {
	found, other := openimage.Matching(all, t.File, t.Name)
	if len(found) == 0 { // RSpec writes the words of the groups before its own
		for _, c := range all {
			if strings.HasSuffix(c.Name, " "+t.Name) {
				found = append(found, c)
			}
		}
		if own := openimage.Own(found, t.File, all...); len(own) > 0 {
			found, other = own, false
		}
	}
	passed := slices.ContainsFunc(found, func(c openimage.Case) bool { return !c.Failed && !c.Skipped })
	switch {
	case slices.ContainsFunc(found, func(c openimage.Case) bool { return c.Failed }):
		return "failed"
	case passed && !other:
		return "passed"
	case len(found) > 0 && !passed && !other:
		return "skipped"
	}
	return ""
}

func ran(o openimage.Outcome) openresult.Run {
	return openresult.Run{Cmd: o.Cmd, Exit: o.Exit, Seconds: o.Seconds, Output: o.Output}
}

func counted(t openimage.TestRun) openresult.Run {
	r := ran(t.Outcome)
	r.Counted, r.FailedNames = t.Counts.Read, t.Failures
	if r.Counted {
		r.Passed, r.Failed, r.Skipped = max(0, t.Counts.Total-t.Counts.Failed-t.Counts.Skipped), t.Counts.Failed, t.Counts.Skipped
	}
	return r
}

// worse says why the run then does not excuse what fails in now; "": it does.
func worse(now, then openimage.TestRun) string {
	return openresult.Worse(counted(then), counted(now))
}

func failed(t openimage.TestRun) bool { return t.Exit != 0 || t.Counts.Failed > 0 }

// split parts names into those of have and the others; each name of have stands for one of names.
func split(names, have []string) (in, out []string) {
	left := slices.Clone(have)
	for _, n := range names {
		if i := slices.Index(left, n); i >= 0 {
			in, left = append(in, n), slices.Delete(left, i, i+1)
		} else {
			out = append(out, n)
		}
	}
	return in, out
}

// text is what the asked file holds; "" when it is not read.
func (j Judge) text(file string) string {
	data, _ := os.ReadFile(filepath.Join(j.Dirs.Project, filepath.FromSlash(file)))
	return string(data)
}

// Run lays the commit over the project and runs the commands. An error means that Underswell could not judge.
func (j Judge) Run(ctx context.Context) (r openresult.Result, err error) {
	data, err := os.ReadFile(filepath.Join(j.Dirs.State, "project.json"))
	if err != nil {
		return r, err
	}
	if j.c, err = openimage.ParseCommands(data); err != nil {
		return r, err
	}
	if err = j.c.SetMachine(j.On); err != nil {
		return r, err
	}
	for k, v := range j.c.Env {
		os.Setenv(k, v)
	}
	r.Test, r.Phase = j.Test, j.Phase
	j.d = openimage.Here(j.Dirs.Project, j.Dirs.State, j.Say)
	if r.Notes, err = j.Dirs.Lay(); err != nil {
		return r, err
	}
	// What another machine runs gets the old reports with the copy: they go before install, those that the change
	// itself brings too, unless the project's Git has the file.
	if j.c.Host != "" {
		if err = j.d.ForgetReports(ctx, j.c, j.tracked); err != nil {
			return r, fmt.Errorf("the old reports could not be removed: %w", err)
		}
	}
	j.stop = func() {}
	defer func() { j.stop() }()
	if !j.setup(ctx, &r) {
		return r, ctx.Err()
	}
	r.Proof = &openresult.Proof{} // from here on a command's output cannot write it: only what is counted below
	elsewhere, asked, after := false, j.Test, j.Phase == "green"
	if cmd := j.c.OneFor(asked.File); cmd == "" {
		r.One = openresult.Run{Exit: 127, Output: "/uw/project.json has no test_one for " + j.Test.File}
	} else {
		one, cases := j.test(ctx, openimage.OneTest(cmd, j.Test.File, j.Test.Name))
		r.One, r.Seen = counted(one), seen(cases, j.Test)
		elsewhere = one.Counts.Elsewhere
		r.Proof.NotBuilt = !one.Counts.Cut && notBuilt(r.One, one.Whole(), asked.File, j.text(asked.File), cases)
		if j.evidence(one.Counts, cases) {
			r.Proof.Named = openimage.Proven(cases, asked.File, asked.Name, false)
		}
		// Only with the change, after a status of 1 to 123, is it asked whether the report has no case of the name.
		j.unshown = after && r.One.Exit > 0 && r.One.Exit <= 123 && j.read(one.Counts, cases) && noCaseOf(r.Proof.Named, cases, asked.File, asked.Name)
		r.Proof.Retried, r.Proof.Unfit = retried(cases), j.unfit(one.Counts)
	}
	if after {
		r.Proof.NotBuilt = false // it is said of the run before the change alone
		if elsewhere && r.Seen == "passed" {
			r.Seen = "" // any file of the project may be there: no proof of a pass, but a failure or a skip still counts
		}
		err = j.all(ctx, &r)
		j.named(&r, r.One.Exit != 0)
	} else {
		j.named(&r, r.One.Exit == 0 || r.One.Exit < 0 || r.One.Exit >= 124) // nothing to prove, or it could not run
		if j.empty {
			r.Notes = append(r.Notes, openresult.NoCase)
		}
		if r.Seen == "skipped" {
			r.Seen = "" // without the change a skip is not said: the result keeps the form it had
		}
	}
	return r, errors.Join(err, ctx.Err())
}

// named ends the output of a refused run that showed no matching case with the example of project.json.
func (j *Judge) named(r *openresult.Result, refused bool) {
	if refused && r.Seen == "" && r.One.Cmd != "" && len(j.c.Example) == 2 && j.c.OneFor(j.c.Example[0]) == j.c.OneFor(j.Test.File) {
		r.One.Output += fmt.Sprintln() + fmt.Sprintf(`The preparation gave this example of a name: "%s" in %s.`, j.c.Example[1], j.c.Example[0])
	}
}

// noTest is the status of a test command that ended well and showed none: not evidence of anything.
const noTest = 127

// test runs one test command. When the project names a report, the old reports go first, the tracked files aside:
// a build tool that finds them runs nothing.
func (j *Judge) test(ctx context.Context, cmd string) (openimage.TestRun, []openimage.Case) {
	report := j.c.Report
	if err := j.d.ForgetReports(ctx, j.c, j.tracked); err != nil && j.Say != nil {
		j.Say("the old reports could not be removed: " + err.Error())
	}
	t, cases := j.d.Test(ctx, j.c, "test", cmd)
	j.silent = report != "" && t.Exit == 0 && !t.Counts.Read && !t.Counts.Cut
	if j.empty = j.silent || t.Exit == 0 && (t.Counts.Short || report != "" && t.Counts.Total == 0); j.empty {
		if t.Counts.Short {
			report = "its own, which ends early,"
		}
		t.Exit, t.Output = noTest, t.Output+"\nThe command ended with 0 and no report of "+report+" shows that a test ran."
	}
	return t, cases
}

// tracked says whether the project's Git has the file: that one is the project's, not a report of an earlier run.
func (j *Judge) tracked(name string) bool {
	return exec.Command("git", "-c", "safe.directory=*", "-C", j.Dirs.Project, "--literal-pathspecs", "ls-files", "--error-unmatch", "--", name).Run() == nil
}

// start starts the application.
func (j *Judge) start(ctx context.Context) (out []openimage.Outcome) {
	out, j.stop = j.d.App(ctx, j.c, 0)
	return out
}

// setup starts the services, installs when a dependency file changed, builds for green and starts the application,
// as the check of the image does. The first failure ends it. When the commands run on another machine, install is
// how the change gets there: it runs at every change.
func (j *Judge) setup(ctx context.Context, r *openresult.Result) bool {
	add := func(o openimage.Outcome) bool {
		r.Setup = append(r.Setup, ran(o))
		return o.Exit == 0
	}
	for _, o := range j.d.Services(ctx, j.c, 0) {
		if !add(o) {
			return false
		}
	}
	if j.c.Host != "" && len(j.c.Install) == 0 {
		return add(openimage.NoInstall())
	}
	var install, build []string
	if j.c.Host != "" || slices.ContainsFunc(j.Dirs.Changed(), func(name string) bool {
		base := filepath.Base(name)
		return dependencies.MatchString(base) || slices.ContainsFunc(j.c.Install, func(c string) bool { return strings.Contains(c, base) })
	}) {
		install = j.c.Install
	}
	j.installed = install
	if j.Phase == "green" {
		build = j.c.Build
	}
	for i, cmd := range append(slices.Clone(install), build...) {
		name := "install"
		if i >= len(install) {
			name = "build"
		}
		if !add(j.d.Command(ctx, j.c, name, cmd)) {
			return false
		}
	}
	started := j.start(ctx)
	// The run before the change does not build, the new file may not compile. A start may still need what build makes.
	if len(build) == 0 && len(j.c.Build) > 0 && diedSoon(started) {
		started = j.builtStart(ctx, started)
	}
	for _, o := range started {
		if !add(o) {
			return false
		}
	}
	return true
}

func unwell(o openimage.Outcome) bool { return o.Exit != 0 }

// diedSoon says that a start failed and that every failed one ended by itself in less than a minute. One that was
// waited for in vain has no status of its own.
func diedSoon(started []openimage.Outcome) bool {
	late := func(o openimage.Outcome) bool { return unwell(o) && (o.Exit < 0 || o.Seconds >= 60) }
	return slices.ContainsFunc(started, unwell) && !slices.ContainsFunc(started, late)
}

// builtStart ends what started, builds once and starts again. Where the build or that start fails, the first start
// is what is told.
func (j *Judge) builtStart(ctx context.Context, first []openimage.Outcome) (out []openimage.Outcome) {
	j.stop()
	asked := filepath.Join(j.Dirs.Project, j.Test.File)
	laid, _ := os.ReadFile(asked)
	for _, cmd := range j.c.Build {
		o := j.d.Command(ctx, j.c, "build", cmd)
		if unwell(o) {
			return first
		}
		out = append(out, o)
	}
	if now, _ := os.ReadFile(asked); !bytes.Equal(now, laid) {
		return first // the build rewrote what was asked for: that is not to be judged
	}
	for _, o := range first { // the status of the first start must not be read as that of the second
		os.Remove(filepath.Join(j.Dirs.State, "log", o.Name+".exit"))
	}
	again := j.start(ctx)
	if slices.ContainsFunc(again, unwell) {
		return first
	}
	return append(out, again...)
}

// longest is how long a test command of the project may take and still run at every change.
const longest = 300

// tooLong says why a command that the image's check ran is not run at every change (owner, 2026-12-24): it was ended
// before its end (124 by the time limit, 137 and 143 by a signal) or it took too long.
func tooLong(then openimage.TestRun) string {
	switch {
	case then.Exit == 124 || then.Exit == 137 || then.Exit == 143:
		return "it did not come to its end in Underswell's check"
	case then.Seconds > longest:
		return fmt.Sprintf("it took %.0f s in Underswell's check", then.Seconds)
	}
	return ""
}

// all runs test_all and the checks, and sorts every failure: failed before the change too, failed once only, or
// new.
func (j *Judge) all(ctx context.Context, r *openresult.Result) error {
	var check openimage.Report
	data, _ := os.ReadFile(filepath.Join(j.Dirs.State, "check.json"))
	json.Unmarshal(data, &check)
	silent, whole, shown := j.silent, false, []string{} // of test_one; a run of test_all on the change; what it shows
	unnamed := false                                    // a pass was read where no case names the test's file
	reported := false                                   // the last suite's counts are of the named report
	var every, last []openimage.Case                    // of the named report: of the change's runs of the suite; of the last
	asked := j.Test
	broke := false // a run of the whole suite of the change failed, or passed no case
	// Deferred: after what settles the failures.
	defer func() { j.showWhole(r, every, broke) }()
	run := func(cmd string) openimage.TestRun {
		if !whole { // a check has no tests to show: its place says so, whatever the test command's text is
			t, cases := j.d.Test(ctx, j.c, "test", cmd)
			r.Proof.Retried = r.Proof.Retried || j.evidence(t.Counts, cases) && retried(cases)
			t.Counts, t.Failures = openimage.Counts{}, nil
			return t
		}
		t, cases := j.test(ctx, cmd)
		reported, r.Proof.Retried = j.evidence(t.Counts, cases), r.Proof.Retried || retried(cases)
		r.Proof.Unfit = r.Proof.Unfit || j.unfit(t.Counts)
		if reported {
			last = cases
		}
		if whole && !t.Counts.Read {
			shown = append(shown, "not")
		} else if whole {
			said := openimage.Shows(cases, j.Test.File, j.Test.Name)
			if said == "passed" && t.Counts.Elsewhere {
				said = "" // any file of the project may be there
			}
			shown = append(shown, said)
			unnamed = unnamed || said == "passed" && len(openimage.Own(cases, asked.File)) == 0
		}
		return t
	}
	type suspect struct {
		cmd   string
		now   openimage.TestRun
		names []string // empty: judged by numbers and exit code
		why   string   // why the image's check does not excuse it
		whole bool
	}
	label := func(t openimage.TestRun) string { return counted(t).Label() }
	// excused keeps a run that failed before too; where nothing was counted the user is told what that leaves open.
	excused := func(now, then openimage.TestRun) {
		r.Before = append(r.Before, label(now))
		if now.Exit != 0 && !now.Counts.Read && !then.Counts.Read {
			r.Notes = append(r.Notes, now.Cmd+": without a count Underswell cannot tell whether more fails now")
		}
	}
	refused := func(t openimage.TestRun, why string) {
		if r.Broken = append(r.Broken, label(t)); why != "" {
			r.Notes = append(r.Notes, why)
		}
	}
	var suspects []suspect
	for i, cmd := range append(slices.Clone(j.c.TestAll), j.c.Checks...) {
		if whole = i < len(j.c.TestAll); whole {
			r.Proof.Suites++
		} else {
			r.Proof.Checks++
		}
		var then openimage.TestRun
		at := slices.IndexFunc(check.Tests, func(t openimage.TestRun) bool { return whole && t.Cmd == cmd })
		if at >= 0 {
			then = check.Tests[at]
		} else if step := slices.IndexFunc(check.Steps, func(o openimage.Outcome) bool { return o.Cmd == cmd && strings.HasPrefix(o.Name, "check-") }); step >= 0 {
			at, then = step, openimage.TestRun{Outcome: check.Steps[step]} // a check: it passed in the image's check
		}
		if why := tooLong(then); why != "" {
			r.Notes = append(r.Notes, "not run at each change: "+cmd+" ("+why+")")
			if r.Proof.Left++; !whole {
				r.Proof.LeftChecks++
			}
			continue
		}
		now := run(cmd)
		if whole && reported {
			r.Proof.Reported++
			every = append(every, last...) // not of the second run, nor of the one before the change
			broke = broke || now.Counts.Untold || !slices.ContainsFunc(last, passedCase)
		}
		r.All = append(r.All, counted(now))
		broke = broke || whole && failed(now)
		if !failed(now) {
			continue
		}
		before, fresh := split(now.Failures, then.Failures)
		r.Before = append(r.Before, before...)
		if len(fresh) == 0 {
			// No new name: only the numbers or the exit code can still say that something is new.
			if at >= 0 && worse(now, then) == "" {
				if len(now.Failures) == 0 {
					excused(now, then)
				}
				continue
			}
		}
		seen, loose := len(shown), unnamed
		again := run(cmd)
		persist := fresh
		done := counted(again).End() == "ended" && !again.Counts.Short // else it confirms nothing and excuses nothing
		if !done && len(shown) > seen && shown[seen] == "passed" {
			shown, unnamed = shown[:seen], loose
		}
		if done && len(fresh) > 0 && (len(again.Failures) > 0 || !failed(again)) {
			var gone []string
			_, beyond := split(again.Failures, then.Failures) // or an old failure of the name confirms the new one
			persist, gone = split(fresh, beyond)
			r.Flaky = append(r.Flaky, gone...)
			if len(persist) == 0 {
				continue
			}
		} else if done && len(fresh) == 0 && (!failed(again) || at >= 0 && worse(again, then) == "") {
			r.Flaky = append(r.Flaky, label(now))
			continue
		}
		why := ""
		if at >= 0 && len(persist) == 0 {
			why = worse(now, then)
		} else if at < 0 {
			why = cmd + ": there is no earlier run of it to compare with"
		}
		suspects = append(suspects, suspect{cmd, now, persist, why, whole})
	}
	fallback := silent && slices.Contains(shown, "passed") && !slices.Contains(shown, "not")
	if said := openimage.Proven(every, asked.File, asked.Name, fallback); fallback {
		r.Proof.Named = said
	} else if said != "" && said != "passed" {
		r.Proof.Named = "ambiguous" // the whole run contradicts what the named case alone told
	}
	if fallback {
		r.One.Exit, r.Seen = 0, "passed"
		r.Notes = append(r.Notes, "test_one wrote no report; the report of test_all shows that the test passed")
		if unnamed {
			r.Notes = append(r.Notes, "no case there names the file: it may be another test of that name")
		}
	}
	if len(suspects) == 0 {
		return nil
	}
	settle := func(tried bool) {
		for _, s := range suspects {
			if !tried { // what fails there may fail only because of what the change left: it excuses nothing
				if r.Broken = append(r.Broken, s.names...); len(s.names) == 0 {
					refused(s.now, s.why)
				}
				continue
			}
			whole = s.whole
			base := run(s.cmd)
			switch why := worse(s.now, base); {
			case len(s.names) > 0:
				_, beyond := split(s.now.Failures, base.Failures) // or an old failure of the name excuses the new one
				broken, before := split(s.names, beyond)
				if narrow := openresult.Narrower(counted(base), counted(s.now)); narrow != "" && len(before) > 0 {
					refused(s.now, narrow) // the names are old; how the run ended or how far it got is not
				}
				r.Before, r.Broken = append(r.Before, before...), append(r.Broken, broken...)
			case why != "":
				refused(s.now, why)
			default:
				excused(s.now, base)
			}
		}
	}
	if j.Base == "" && j.c.Host == "" { // no commit before the change: nothing more excuses
		settle(false)
		return nil
	}
	return j.onBase(ctx, r, settle)
}

// onBase lays the commit before the change, builds it, calls f and lays the change back. f is told whether that commit
// could be tried: it was built and its application started. On another machine it never is: what is there is the
// change's copy, and no other one is made.
func (j *Judge) onBase(ctx context.Context, r *openresult.Result, f func(tried bool)) error {
	if j.c.Host != "" {
		r.Notes = append(r.Notes, openresult.Uncompared)
		f(false)
		return nil
	}
	dir, err := os.MkdirTemp("", "uw-base")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	tree := filepath.Join(dir, "tree")
	for _, args := range [][]string{{"read-tree", j.Base}, {"--work-tree=" + tree, "checkout-index", "--all", "--force"}} {
		if err := os.MkdirAll(tree, 0o755); err != nil {
			return err
		}
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", j.Dirs.Work}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_INDEX_FILE="+filepath.Join(dir, "index"))
		if out, err := cmd.CombinedOutput(); err != nil {
			return errors.New("the commit before the change could not be read: " + strings.TrimSpace(string(out)))
		}
	}
	fails := func(o openimage.Outcome) bool { return o.Exit != 0 }
	lay := func(work string) (built bool, err error) {
		d := j.Dirs
		d.Work = work
		_, err = d.Lay()
		built = true
		for _, cmd := range append(slices.Clone(j.installed), j.c.Build...) { // what the change installed is not that commit's
			built = !fails(j.d.Command(ctx, j.c, "build", cmd)) && built
		}
		return built, err
	}
	j.stop()
	tried, err := lay(tree)
	if err != nil {
		return err
	}
	const counts = ": every new failure here counts as one of the change"
	if !tried {
		r.Notes = append(r.Notes, "the commit before the change did not build over what the change built"+counts)
	} else if tried = !slices.ContainsFunc(j.start(ctx), fails); !tried {
		r.Notes = append(r.Notes, "the application did not start at the commit before the change"+counts)
	}
	f(tried)
	j.stop()
	_, err = lay(j.Dirs.Work)
	return err
}
