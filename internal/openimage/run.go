package openimage

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"underswell/internal/redact"
)

// Outcome is one command that Underswell ran. Exit is -1 when no sign of life came in time, or nothing ran.
type Outcome struct {
	Name, Cmd string
	Exit      int
	Seconds   float64
	Output    string // the end of it
	whole     string // all of it, for the counting
	Sum       string `json:"-"`          // of all of it with the times made equal
	Older     bool   `json:",omitempty"` // its sign showed up before it was started: no proof of this start (--on)
	Ended     bool   `json:",omitempty"` // a start without a port that ran to its end and ended well: nothing is left running
	Disagrees bool   `json:",omitempty"` // of a kept application: up by its port, not by its own sign
}

// Whole is all of the output, of which Output keeps the end.
func (o Outcome) Whole() string { return o.whole }

// volatile is what differs from run to run by itself: durations, times of day and dates. Other numbers say something.
var volatile = regexp.MustCompile(`\b[0-9]+([.,][0-9]+)*\s?(ns|µs|us|ms|s|secs?|seconds?|m|mins?|minutes?)\b|\b[0-9]{2}:[0-9]{2}:[0-9]{2}([.,][0-9]+)?|\b[0-9]{4}-[0-9]{2}-[0-9]{2}`)

// endedNote is what is said of such a start.
const endedNote = "ran and ended well"

// filter is what the kept output goes through.
var filter = redact.Text

// filtered is how much of the end of an output goes through it: far more than the 4000 bytes that are kept, so that a
// large output costs no more.
const filtered = 64 << 10

// filterPart is the part of output that is filtered: its last bytes, from the start of a line where it has one. A private
// key block that is open there gets its first line again, by which alone it is known.
func filterPart(output string) string {
	output = strings.TrimRight(output, "\n")
	from := len(output) - filtered
	if from <= 0 {
		return output
	}
	if i := strings.IndexByte(output[from-1:], '\n'); i >= 0 {
		from += i
	}
	before, part := output[:from], output[from:]
	if i := strings.LastIndex(before, "PRIVATE KEY-----"); i >= 0 {
		if j := strings.LastIndex(before[:i], "-----"); j >= 0 && strings.HasPrefix(before[j:], "-----BEGIN ") {
			return "-----BEGIN PRIVATE KEY-----\n" + part
		}
	}
	return part
}

// OlderNote is what is said of such a start.
const OlderNote = "something older already answered there before this start, so its check is no proof of this start"

func (d Docker) outcome(name, cmd string, from time.Time, exit int, output string, ended ...bool) Outcome {
	// What is kept and said goes through the filter by shape first: after a cut, a secret may have lost the start by
	// which it is known. whole and Sum stay as the command printed them, for the counting and the comparing.
	// The command's time ends here: the filter's own is not part of it.
	seconds := time.Since(from).Round(100 * time.Millisecond).Seconds()
	kept, _ := filter(filterPart(output))
	lines := strings.Split(strings.TrimRight(kept, "\n"), "\n")
	out := strings.Join(lines[max(0, len(lines)-40):], "\n")
	o := Outcome{Name: name, Cmd: cmd, Exit: exit, Seconds: seconds, Output: out[max(0, len(out)-4000):], whole: output, Sum: fmt.Sprintf("%x", sha256.Sum256([]byte(volatile.ReplaceAllString(output, "0")))), Ended: slices.Contains(ended, true)}
	if d.Say != nil {
		said := "ok"
		if exit != 0 {
			last := lines[len(lines)-1]
			said = "failed (" + strconv.Itoa(exit) + "): " + last[max(0, len(last)-4000):]
		} else if o.Ended {
			said = endedNote
		}
		d.Say(fmt.Sprintf("  %s: %s, %.0f s", name, said, o.Seconds))
	}
	return o
}

// Exec runs a command in the project's folder of the container, in the shell that the agent has too: a login shell
// would set PATH anew and lose the project's own. A command that ends with another status than zero is an error
// with its output.
func (d Docker) Exec(ctx context.Context, container, command string) (string, error) {
	return d.execAs(ctx, container, "root", command)
}

func (d Docker) execAs(ctx context.Context, container, user, command string) (string, error) {
	return d.runAs(ctx, container, user, command)
}

// runAs is execAs with the command's own words before the shell.
func (d Docker) runAs(ctx context.Context, container, user, command string, before ...string) (string, error) {
	args := append(append([]string{"exec", "--user=" + account(user)}, d.given()...), home(user), "--workdir="+d.dir(), container)
	args = append(args, before...)
	return d.run(ctx, nil, append(args, "bash", "-c", umask+"{ "+command+"\n} 2>&1")...)
}

// with gives the commands that d runs the file's settings, of which a container that becomes an image keeps none.
func (d Docker) with(env map[string]string) Docker {
	d.settings = nil
	for k, v := range env {
		d.settings = append(d.settings, k+"="+v)
	}
	return d
}

// given are those settings as docker exec takes them.
func (d Docker) given() (args []string) {
	for _, e := range d.settings {
		args = append(args, "--env="+e)
	}
	return args
}

// umask is what every command in the project's container starts with: docker exec gives 0000, and programs such
// as sudo refuse files that everyone may write.
const umask = "umask 022; "

// account is dev, as the agent's own commands were (dev has sudo), unless the file asks for root.
func account(user string) string {
	if user == "root" {
		return user
	}
	return "dev"
}

// home is the account's own: the image keeps HOME=/root from the agent's container.
func home(user string) string {
	if account(user) == "root" {
		return "--env=HOME=/root"
	}
	return "--env=HOME=/home/dev"
}

// command runs a command to its end; past the limit it is ended inside the container, with what it said.
func (d Docker) command(ctx context.Context, container, user, name, cmd string, limit time.Duration) Outcome {
	if limit == 0 {
		limit = 30 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, limit+time.Minute)
	defer cancel()
	from := time.Now()
	out, err := d.runAs(ctx, container, user, cmd, "timeout", "--kill-after=10", strconv.FormatFloat(limit.Seconds(), 'f', 3, 64))
	exit := 0
	if err != nil {
		var e *exec.ExitError
		if exit = -1; errors.As(err, &e) {
			exit = e.ExitCode()
		}
		if out == "" {
			// Docker had nothing to add either: the command itself ended so.
			if out = err.Error(); exit >= 0 && strings.HasSuffix(out, ": ") {
				out = fmt.Sprintf("the command printed nothing: it ended with status %d after %.1f s", exit, time.Since(from).Seconds())
			}
		}
	}
	return d.outcome(name, cmd, from, exit, out)
}

// start starts a step in the background and waits for its sign of life.
func (d Docker) start(ctx context.Context, container, user, name string, s Step, wait time.Duration) Outcome {
	from, log := time.Now(), d.state()+"/log/"+name
	// The subshell keeps an "exit" of the command from skipping the record of its status.
	script := umask + "rm -f " + log + ".exit; (\n" + s.Cmd + "\n) >" + log + ".log 2>&1; echo $? >" + log + ".exit"
	if _, err := d.run(ctx, nil, append(append([]string{"exec", "--detach", "--user=" + account(user)}, d.given()...), home(user), "--workdir="+d.dir(), container, "bash", "-c", script)...); err != nil {
		return d.outcome(name, s.Cmd, from, -1, err.Error())
	}
	ready, app := s.sign(), strings.HasPrefix(name, "start")
	for end := from.Add(wait); ; {
		status, _ := d.most(oneFile).Exec(ctx, container, "cat "+log+".exit 2>/dev/null || true")
		exit, err := strconv.Atoi(strings.TrimSpace(status))
		ended := err == nil
		up := ended && exit == 0 && ready == ""
		if ready != "" && (!ended || exit == 0) && d.probe(ctx, container, user, ready, time.Until(end)) == nil {
			// Another process may have answered: what was started must not end with a failure right after.
			// One that ended with zero left its server behind.
			time.Sleep(settle)
			status, _ = d.most(oneFile).Exec(ctx, container, "cat "+log+".exit 2>/dev/null || true")
			exit, err = strconv.Atoi(strings.TrimSpace(status))
			ended = err == nil
			up = !ended || exit == 0
		}
		// An application's start without a port that ended with zero ran and ended well, unless its ready check fails.
		// One with a port that has ended runs only when the port answers, whatever its ready check says.
		once := up && app && s.Port == 0 && ended && exit == 0
		if once {
		} else if app && ready != "" && ended && exit == 0 {
			up = up && d.probe(ctx, container, user, s.portSign(), time.Until(end)) == nil
		}
		// A ready sign can count on sample data, which what the user typed changes for ever.
		disagrees := d.kept && !up && !ended && s.Port != 0 && ready != "" && time.Since(from) >= min(keptWait, wait) &&
			d.probe(ctx, container, user, s.portSign(), probeLimit) == nil
		up = up || disagrees
		if up || (ended && exit != 0) || time.Now().After(end) || ctx.Err() != nil {
			said, _ := d.most(oneFile).Exec(ctx, container, "tail -c "+strconv.Itoa(oneFile)+" "+log+".log")
			switch {
			case up:
				exit = 0
			case !ended || exit == 0:
				exit = -1
			}
			o := d.outcome(name, s.Cmd, from, exit, said, once)
			o.Disagrees = disagrees
			return o
		}
		time.Sleep(300 * time.Millisecond)
	}
}

// sign is the command that shows the step up: Ready, or else a look at Port, or "" when the command runs to its end.
func (s Step) sign() string {
	if s.Ready == "" && s.Port != 0 {
		return s.portSign()
	}
	return s.Ready
}

// portSign is the look at the port, on the machine where the application runs. On another machine it goes through
// ssh to that machine's own localhost, where a development server listens: the connection to a port that nobody
// has ends by itself in a moment, the one to a server is held or says something.
func (s Step) portSign() string {
	port := strconv.Itoa(s.Port)
	if s.at == "" {
		return "exec 3<>/dev/tcp/localhost/" + port
	}
	return "b=$(timeout 6 ssh -o ConnectTimeout=3 -W localhost:" + port + " win < <(exec sleep 7 2>/dev/null) 2>/dev/null | head -c 1 | wc -c; " +
		`exit ${PIPESTATUS[0]}); [ $? = 124 ] || [ "$b" -gt 0 ]`
}

// A ready probe has probeLimit at most; settle is how long after it the started command is looked at again.
const probeLimit, settle = time.Minute, time.Second

// probe asks once whether a step is up, in no more than the rest of the step's time.
func (d Docker) probe(ctx context.Context, container, user, ready string, rest time.Duration) error {
	limit := min(probeLimit, rest)
	if limit < time.Millisecond { // "timeout 0" would be no limit at all
		return context.DeadlineExceeded
	}
	ctx, cancel := context.WithTimeout(ctx, limit+5*time.Second)
	defer cancel()
	_, err := d.runAs(ctx, container, user, ready, "timeout", "--kill-after=1", strconv.FormatFloat(limit.Seconds(), 'f', 3, 64))
	return err
}

// prepare makes the logs of a new or restarted container writable by either user, and gives dev the files that
// root made in the project. Files of other accounts (a database's folder) stay as they are.
func (d Docker) prepare(ctx context.Context, container, user string) {
	own := ""
	if account(user) == "dev" {
		own = "; find " + d.dir() + " -user root -exec chown -h dev:dev {} +" // a chown of a file, also to the owner it has, copies it whole
	}
	log := d.state() + "/log"
	d.Exec(ctx, container, "mkdir -p "+log+"; rm -rf "+log+"/*; chmod 1777 "+log+"; touch "+log+"/mark"+own)
}

func (d Docker) services(ctx context.Context, container string, c Commands, wait time.Duration) (out []Outcome) {
	for i, s := range c.Services {
		out = append(out, d.start(ctx, container, c.User, "service-"+strconv.Itoa(i+1), s, wait))
	}
	return out
}

// app starts the application's commands, in the file's order.
func (d Docker) app(ctx context.Context, container string, c Commands, l Limits) (out []Outcome) {
	for i, s := range c.Starts {
		name := "start"
		if len(c.Starts) > 1 {
			name += "-" + strconv.Itoa(i+1)
		}
		out = append(out, d.start(ctx, container, c.User, name, s, l.Ready))
	}
	return out
}

// older looks, before the application is started, whether a start's sign shows already on the other machine of
// --on: something that an earlier start left there, or another program.
func (d Docker) older(ctx context.Context, container string, c Commands) []bool {
	older := make([]bool, len(c.Starts))
	for i, s := range c.Starts {
		if ready := s.sign(); c.Host != "" && ready != "" {
			older[i] = d.probe(ctx, container, c.User, ready, 10*time.Second) == nil
		}
	}
	return older
}

// mark notes on the starts' outcomes which of their signs showed before them.
func mark(starts []Outcome, older []bool) []Outcome {
	for i := range starts {
		starts[i].Older = older[i]
	}
	return starts
}

// checks runs the file's checks of the started application, when all before them came up.
func (d Docker) checks(ctx context.Context, container string, c Commands, l Limits, before []Outcome) (out []Outcome) {
	if !allZero(before) {
		return nil
	}
	for i, cmd := range c.Checks {
		out = append(out, d.command(ctx, container, c.User, "check-"+strconv.Itoa(i+1), cmd, l.Ready))
	}
	return out
}

// open starts a new container of image with what the commands say about its network and ports.
func (d Docker) open(ctx context.Context, image Image, container string, c Commands, l Limits, cut []string, ports ...string) (string, []string, error) {
	cut = once(cut, c.Outside)
	if image.Real {
		cut = nil
	}
	var env []string
	for k, v := range c.Env {
		env = append(env, k+"="+v)
	}
	if !l.run { // the job's own; an application's container is never removed by its name
		if err := d.Clear(ctx, container); err != nil {
			return "", nil, err
		}
	}
	id, err := d.create(ctx, image.ID, container, l, env, cut, ports...)
	return id, cut, err
}

// Running is a started project: what came up and what did not, and the result of the last check of its image.
type Running struct {
	Image     Image
	Container string // its ID
	Commands  Commands
	Ports     []Published // of every part that came up and has a port, the page first
	Up        bool        // something of it keeps running
	Steps     []Outcome
	Behind    bool     // Image is not the newest version
	Later     bool     // and no newer one is known to have failed
	Checked   *Report  // nil: Underswell has not checked this image
	Notes     []string // what became of the kept application
}

// Run starts the project's application: its services, then its start commands. Their ports are published on
// 127.0.0.1. The servers of cut and of the field outside are cut off, unless the image is of --real-services. A
// project started before is stopped first; the same version is started in the same container, with what is in it.
// A new version gets a new one and the former is kept. What came up stays, also when something else did not.
func (d Docker) Run(ctx context.Context, project string, l Limits, cut []string) (Running, error) {
	return d.runProject(ctx, project, l, cut, false)
}

func (d Docker) runProject(ctx context.Context, project string, l Limits, cut []string, clean bool) (r Running, err error) {
	all, err := d.images(ctx, project)
	if err != nil {
		return r, err
	}
	r.Image = newest(all)
	if l.Image != "" { // that one or none: never another in its place
		i := slices.IndexFunc(all, func(i Image) bool { return i.ID == l.Image })
		if i < 0 {
			return r, fmt.Errorf("the version %s of %s is not there; nothing was started", l.Image, project)
		}
		r.Image = all[i]
	}
	r.Behind, r.Later = place(all, slices.IndexFunc(all, func(i Image) bool { return i.ID == r.Image.ID }))

	if r.Commands, err = d.Commands(ctx, r.Image.ID); err != nil {
		return r, err
	}
	c := r.Commands
	l.Keep, l.run = true, true // of the application's containers alone
	if clean && r.Image.On != "" {
		return r, fmt.Errorf("the data of %s is on %s, not here: --clean-data does nothing there", project, r.Image.On)
	}
	r.Checked = d.checked(ctx, r.Image)
	have, err := d.apps(ctx, project)
	if err != nil {
		return r, err
	}
	if err = d.leftOver(ctx, project, have["next"]); err != nil {
		return r, err
	}
	app, before := have["app"], have["before"]
	if swap := have["swap"]; swap != "" { // ended inside --before: it holds what was typed
		role := "app"
		if app != "" {
			role = "before"
		}
		if app != "" && before != "" {
			return r, fmt.Errorf("%s has one application container too many; nothing is changed", project)
		}
		if err = d.rename(ctx, swap, role, project); err != nil {
			return r, err
		}
		if app == "" {
			app = swap
		} else {
			before = swap
		}
	}
	if app == "" && before != "" { // ended between the two renames
		if err = d.rename(ctx, before, "app", project); err != nil {
			return r, err
		}
		app, before = before, ""
	}
	var notes []string
	old, earlier, replaced := have["run"], false, false // earlier: app is what an earlier release started
	switch {
	case old == "" || clean: // --clean-data removes it once the new one is there
	case app != "": // kept as it is: a stop would remove it
		if err = d.setAside(ctx, old, project); err != nil {
			return r, err
		}
	default:
		app, earlier = old, true
	}
	stays := func(why string) error {
		return fmt.Errorf("the application that an earlier release started holds what you typed and stays as it is: %s. To replace it and lose what you typed: underswell project run %s --clean-data", why, project)
	}
	var last map[int]int
	var former Running
	role := "app"
	if app != "" {
		if former, err = d.containerOf(ctx, all, app); err != nil {
			return r, err
		}
		had, e := d.cutOf(ctx, app)
		if e != nil {
			return r, e
		}
		cut = once(cut, had, former.Commands.Outside)
		if last = d.numbers(ctx, app); len(last) == 0 {
			if last, err = d.bound(ctx, app); err != nil {
				return r, err
			}
		}
		switch {
		case earlier && r.Image.On != "":
			return r, fmt.Errorf("an earlier release started this application and its data is on %s; to end it here: underswell project stop %s, then run it again", r.Image.On, project)
		case earlier && len(c.Data) == 0:
			return r, stays("this version does not say where the application keeps its data")
		case earlier: // paused, not stopped, while its data is read
			if _, err = d.run(ctx, nil, "pause", app); err != nil && !strings.Contains(err.Error(), "already paused") {
				return r, stays(err.Error())
			}
			defer func() {
				if !replaced {
					if _, e := d.run(context.WithoutCancel(ctx), nil, "unpause", app); e != nil {
						err = errors.Join(err, fmt.Errorf("it is still paused (docker unpause %s): %w", app, e))
					}
				}
			}()
			last = nil // it holds its ports
		default:
			if err = d.End(ctx, app); err != nil {
				return r, err
			}
			if !clean && sameVersion(all, former.Image.ID, r.Image) && (former.Image.ID == r.Image.ID || d.everUp(ctx, app)) {
				former, err = d.startKept(ctx, project, app, former, l, cut)
				return d.withKept(ctx, project, former, notes...), err
			}
			if was, _ := d.lastSeen(ctx, app); !clean && was.Refused != "" && sameVersion(all, was.Refused, r.Image) {
				former, err = d.startKept(ctx, project, app, former, l, cut)
				former = d.withKept(ctx, project, former, append(notes, "the newest version did not come up with your data, or you went back from it: it is not tried again, the next one is. This is the former one")...)
				return former, err
			}
		}
	}
	replaces := app != "" || clean && old != "" // there is something that only a whole start takes the place of
	if replaces {
		role = "next" // the name of the application is taken only when this one is up
	}
	// The one way back to what there was when the new version is not taken.
	back := func(why string) (Running, error) {
		if earlier {
			return r, stays(why)
		}
		if app == "" {
			return r, errors.New(why)
		}
		former, err = d.startKept(ctx, project, app, former, l, cut)
		if err == nil && cameUp(former) {
			why += "; the former one runs again, with what you typed"
		} else {
			why += "; the former one does not run either; what you typed is in it"
		}
		if err != nil {
			err = fmt.Errorf("%s: %w", why, err)
		}
		return d.withKept(ctx, project, former, append(notes, why)...), err
	}
	// On another machine the data is there; --clean-data throws it away.
	goesAlong := app != "" && !clean && r.Image.On == ""
	container := d.name(role + "-" + project)
	ports := c.ports()
	wanted := numbered(ports, last)
	if earlier {
		wanted = anyNumber(ports)
	}
	id, _, err := d.open(ctx, r.Image, container, c, l, cut, wanted...)
	if err != nil && !NameTaken(err) {
		// A number can be taken between the look and the start: any free one then.
		id, _, err = d.open(ctx, r.Image, container, c, l, cut, anyNumber(ports)...)
	}
	if NameTaken(err) {
		return r, underWay(project, err)
	}
	if err != nil {
		if app == "" {
			return r, err
		}
		return back("the new version's container could not be made: " + err.Error())
	}
	// Nothing of the project has started in the new container: it may go.
	drop := func(why string) (Running, error) {
		if e := d.Remove(context.WithoutCancel(ctx), id); e != nil {
			why += "; its new container " + id + " could not be removed: " + e.Error()
		}
		return back(why)
	}
	var copied, said []string
	whole := false
	if goesAlong && len(c.Data) > 0 {
		copied, said, whole, err = d.carry(ctx, app, id, former.Commands, c)
		if ctx.Err() != nil {
			return r, errors.Join(ctx.Err(), d.Remove(context.WithoutCancel(ctx), id))
		}
		if err != nil {
			return drop("your data could not be copied to the new version: " + err.Error())
		}
		if earlier && !whole {
			return drop("not all of its data could be copied; " + strings.Join(said, "; "))
		}
		d.kept = len(copied) > 0
	}
	r, err = d.bringUp(ctx, id, r, l)
	r.Notes = append(append(notes, said...), r.Notes...)
	refused := replaces && !cameUp(r) || len(copied) > 0 && comesBack(r)
	if err != nil || ctx.Err() != nil || refused || app == "" && !r.Up || earlier && comesBack(r) {
		// Something of the project ran in it, and someone may have typed: it is stopped and kept.
		after := context.WithoutCancel(ctx)
		e := errors.Join(d.End(after, id), d.setAside(after, id, project))
		switch {
		case ctx.Err() != nil:
			return r, errors.Join(ctx.Err(), e)
		case app == "" && replaces:
			return r, errors.Join(errors.New("the new version does not come up: the application that an earlier release started stays as it is"), err, e)
		case app == "":
			return d.withKept(ctx, project, r), errors.Join(err, e)
		case e != nil:
			return r, errors.Join(errors.New("the new version was not taken and could not be set aside"), err, e)
		}
		why := "the new version does not come up"
		if err != nil {
			why += ": " + err.Error()
		} else if len(copied) > 0 {
			d.refused = r.Image.ID
			why += " with your data. Tell the agent: the start must bring a database of the former version up to date"
		} else {
			d.refused = r.Image.ID
		}
		return back(why)
	}
	d.keepSeen(ctx, r, false)
	if replaces {
		// The new one takes the name first; only then does anything go.
		if app != "" && !earlier {
			if before != "" {
				if err = d.setAside(ctx, before, project); err != nil {
					return r, err
				}
			}
			if err = d.rename(ctx, app, "before", project); err != nil {
				return r, err
			}
		}
		if err = d.rename(ctx, id, "app", project); err != nil {
			return r, err
		}
		replaced = !earlier || whole
	}
	way := "underswell project run " + project + " --before"
	switch {
	case clean:
		err = d.dropAll(ctx, project, id)
	case earlier && !whole: // nothing was copied: it stays, and runs again
		err = d.setAside(ctx, app, project)
	case earlier: // its data went over whole and the new version is up; it stays paused, for what it had not written yet
		err = d.setAside(ctx, app, project)
		r.Notes = append(r.Notes, "your data was kept: "+strings.Join(copied, ", ")+". The application's addresses may have changed. The one that the earlier release started stays paused until Docker or this machine is started again")
	case app == "":
	case whole:
		r.Notes = append(r.Notes, "your data was kept: "+strings.Join(copied, ", ")+". Sample data that the agent added is not in it; to start with that and throw yours away: underswell project run "+project+" --clean-data")
	case len(copied) > 0:
		r.Notes = append(r.Notes, "only "+strings.Join(copied, ", ")+" was copied; all that you typed stays in the former version: "+way)
	case r.Image.On != "":
	case c.Data != nil && len(c.Data) == 0:
		r.Notes = append(r.Notes, "this version says that there is nothing to keep; what you typed stays in the former version: "+way)
	default:
		r.Notes = append(r.Notes, "this version does not say where the application keeps its data; what you typed stays in the former version: "+way)
	}
	return d.withKept(ctx, project, r), err
}

// withKept is r with before ahead of its own notes, and after them the line of the earlier containers.
func (d Docker) withKept(ctx context.Context, project string, r Running, before ...string) Running {
	r.Notes = append(slices.Clip(before), r.Notes...)
	if note := d.keptNote(ctx, project, r.Image.On); note != "" {
		r.Notes = append(r.Notes, note)
	}
	return r
}

// bringUp runs the version's commands in the container, which runs, and publishes what came up.
func (d Docker) bringUp(ctx context.Context, container string, r Running, l Limits) (Running, error) {
	c := r.Commands
	if l.Ready == 0 {
		l.Ready = 10 * time.Minute
	}
	r.Container = container
	d.prepare(ctx, container, c.User)
	services := d.services(ctx, container, c, l.Ready)
	older := d.older(ctx, container, c)
	starts := mark(d.app(ctx, container, c, l), older)
	r.Steps = slices.Concat(services, starts)
	r.Steps = append(r.Steps, d.checks(ctx, container, c, l, r.Steps)...)
	r.Up = slices.ContainsFunc(services, func(o Outcome) bool { return o.Exit == 0 })
	for i, o := range starts {
		if o.Exit == 0 && !o.Ended && (c.Starts[i].Port != 0 || c.Starts[i].Ready != "") {
			r.Up = true // with neither, it ran to its end
		}
		if o.Disagrees {
			r.Notes = append(r.Notes, o.Name+" answers, but its own sign does not agree with your data")
		}
	}
	var err error
	r.Ports, err = d.publishUp(ctx, container, c, services, starts)
	return r, err
}

func (d Docker) publish(ctx context.Context, container, host string, port int) (string, error) {
	// A server on the container's localhost alone is not reached by the published port: carry it. A server on
	// every address already holds the port, and then socat ends at once.
	forward := fmt.Sprintf("exec socat TCP-LISTEN:%d,bind=$(hostname -i | cut -d' ' -f1),fork,reuseaddr TCP:localhost:%d", port, port)
	if host != "" { // the other machine's localhost, for as long as this container runs
		forward = fmt.Sprintf("while :; do ssh -N -o ServerAliveInterval=30 -o ExitOnForwardFailure=yes -L $(hostname -i | cut -d' ' -f1):%d:localhost:%d win; sleep 2; done", port, port)
	}
	if _, err := d.run(ctx, nil, "exec", "--detach", container, "sh", "-c", forward); err != nil {
		return "", err
	}
	out, err := d.run(ctx, nil, "port", container, strconv.Itoa(port)+"/tcp")
	address := strings.TrimSpace(strings.Split(out, "\n")[0])
	return local(address), err
}

// local gives a project's address by the name localhost, never as 127.0.0.1: the console is there, and a
// browser would send its cookie to any port of that host. A development server may also answer to that name
// alone (IIS Express).
func local(address string) string { return strings.Replace(address, "127.0.0.1:", "localhost:", 1) }

// RunListArgs are the docker arguments that give the IDs of the containers in which a started project can run,
// nothing when there is none.
func (d Docker) RunListArgs(project string) []string {
	return append([]string{"ps", "--all", "--quiet", "--no-trunc", "--filter", "name=^/" + d.name("(app|next|swap|run)-"+project) + "$"}, mine(project)...)
}

// RunContainer are those containers, each with the time of the start that runs in it: what stops a project reads
// them first, so that it stops these starts and no later one. do is how the caller reaches the daemon.
func (d Docker) RunContainer(ctx context.Context, do Command, project string) (map[string]string, error) {
	out, err := do(ctx, d.RunListArgs(project)...)
	seen := map[string]string{}
	for _, id := range strings.Fields(out) {
		if seen[id], err = startedAt(ctx, do, id); err != nil {
			break
		}
	}
	return seen, err
}

func startedAt(ctx context.Context, do Command, id string) (string, error) {
	out, err := do(ctx, "inspect", "--format", "{{.State.StartedAt}}", id)
	return strings.TrimSpace(out), err
}

// EndSeen ends the containers of RunContainer that were not started again since.
func EndSeen(ctx context.Context, do Command, seen map[string]string) (err error) {
	for id, was := range seen {
		now, e := startedAt(ctx, do, id)
		if e == nil && now == was {
			e = end(ctx, do, id)
		}
		err = errors.Join(err, e)
	}
	return err
}

// Remove removes a container by its ID, running or not.
func (d Docker) Remove(ctx context.Context, id string) error { return d.remove(ctx, id) }

// remove also removes the project's network when this was its last container. The container's own anonymous
// volumes go with it: a project's image declares one (/run/uw). Docker never removes a named volume by this.
func (d Docker) remove(ctx context.Context, id string) error {
	network, _ := d.run(ctx, nil, "container", "inspect", "--format", "{{.HostConfig.NetworkMode}}", id)
	_, err := d.run(ctx, nil, "rm", "--force", "--volumes", id)
	if network = strings.TrimSpace(network); err == nil && strings.HasPrefix(network, d.NetworkName("")) {
		DropNetwork(ctx, d.Output, network)
	}
	return err
}

// Stop stops a project that Run started, and keeps its container.
func (d Docker) Stop(ctx context.Context, project string) error {
	seen, err := d.RunContainer(ctx, d.Output, project)
	if err != nil {
		return err
	}
	return EndSeen(ctx, d.Output, seen)
}
