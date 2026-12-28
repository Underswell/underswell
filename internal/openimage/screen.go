package openimage

import (
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"
)

var secretRuns = regexp.MustCompile(`(?i)(://[^/\s:@]*:)[^@\s/]+(@)|((?:pass(?:word|wd)?|pwd|secret|token|api_?key)[a-z_]*["']?\s*[=:]\s*)[^\s"',;&]+()`)

// scrub takes passwords and keys out of a line that is shown: of addresses, of settings and of the env values.
func scrub(line string, env map[string]string) string {
	line = secretRuns.ReplaceAllString(line, "${1}${3}***${2}")
	for name, v := range env {
		if len(v) >= 4 && secretRuns.MatchString(name+"="+v) {
			line = strings.ReplaceAll(line, v, "***")
		}
	}
	return line
}

// Screen is the one screen of project run: the address, what runs and what does not, the tests of
// Underswell's own run, what was changed, what is needed and the outside servers.
func Screen(w io.Writer, name string, r Running) {
	c := r.Commands
	say := func(format string, args ...any) { fmt.Fprintln(w, scrub(fmt.Sprintf(format, args...), c.Env)) }
	say("%s: %s", name, c.What)
	if r.Behind {
		made, _ := time.Parse(time.RFC3339Nano, r.Image.Time)
		how := "runs"
		if len(r.Steps) == 0 || slices.ContainsFunc(r.Steps, func(o Outcome) bool { return o.Exit != 0 }) {
			how = "was started"
		}
		newer := "the newest one did not pass"
		if r.Later {
			newer = "a later version exists"
		}
		say("the version of %s %s; %s", made.Local().Format("2006-01-02 15:04"), how, newer)
	}
	for _, p := range r.Ports {
		url := p.Address
		if p.HTTP {
			url = "http://" + url
		}
		if p.Page {
			say("address: %s", url)
		} else {
			say("also: %s at %s", p.Name, url)
		}
		if p.Taken() {
			say("%d is taken on this machine; the page may look for it there", p.Port)
		}
	}
	step := func(o Outcome, when string) {
		if o.Exit == 0 {
			return
		}
		if o.Cmd == "" {
			say("does not run%s: %s: %s", when, o.Name, o.Output)
			return
		}
		say("does not run%s: %s %q (exit %d)", when, o.Name, o.Cmd, o.Exit)
		lines := strings.Split(o.Output, "\n")
		for _, l := range lines[max(0, len(lines)-3):] {
			say("    %.160s", l)
		}
	}
	for _, o := range r.Steps {
		if o.Exit == 0 && o.Older {
			say("started, not proved: %s %q: %s", o.Name, o.Cmd, OlderNote)
		} else if o.Ended {
			say("%s: %s %q", endedNote, o.Name, o.Cmd)
		} else if o.Exit == 0 {
			say("runs: %s %q", o.Name, o.Cmd)
		}
		step(o, "")
	}
	if len(r.Steps) == 0 {
		say("there is nothing to start")
	}
	if r.Checked == nil {
		say("Underswell has not checked this project yet")
	} else {
		for _, o := range r.Checked.Steps {
			step(o, " in Underswell's check")
		}
		for _, o := range r.Checked.Again {
			step(o, " after a stop and a start")
		}
		for _, t := range r.Checked.Tests {
			say("tests in Underswell's check: %q: %s (exit %d)", t.Cmd, t.Counts, t.Exit)
		}
		if len(r.Checked.Tests) == 0 {
			say("tests: the project names none")
		}
	}
	for _, line := range c.Changed {
		say("changed: %s", line)
	}
	for _, line := range c.Needs {
		say("needs from you: %s", line)
	}
	if len(c.Later) > 0 {
		say("not set up: %s", strings.Join(c.Later, "; "))
	}
	names, addresses := Targets(c.Outside)
	if servers := strings.Join(append(names, addresses...), ", "); servers != "" {
		how := "cut off"
		if r.Image.Real {
			how = "CAN BE REACHED, what is done there is real"
		} else if c.Host != "" {
			how = "cut off here, NOT on " + c.Host
		}
		say("outside servers (%s): %s", how, servers)
	}
	if r.Up {
		say("stop it with: underswell project stop %s", name)
	}
}
