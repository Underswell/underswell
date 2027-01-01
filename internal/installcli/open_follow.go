package installcli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"underswell/internal/openimage"
)

// The job that gets an open project running is one container of the application image, started by the command and
// left to itself: it has the application's attempt mounts and the installation's network, its log is the progress
// and the result, and no registered project is needed.

// openJobName is the job's container.
func openJobName(env Env, name string) string {
	d, _ := openDocker(env)
	return openimage.JobName(d.Prefix, name)
}

// openJobState is the job's state as the daemon says it ("running 0", "exited 1") and its ID, both empty when
// there is none. job is its name or its ID.
func openJobState(ctx context.Context, env Env, job string) (state, id string, err error) {
	if state, id, err = jobStateAt(ctx, env, job); state == "" {
		return "", "", err
	}
	if owned, err := openimage.Container(ctx, openDaemon(env), job); err != nil || owned == "" {
		return "", "", err
	}
	return state, id, nil
}

// jobStateAt reads a job known to be ours.
func jobStateAt(ctx context.Context, env Env, job string) (state, id string, err error) {
	res, err := env.Runner.Run(ctx, docker("inspect", "--format", "{{.State.Status}} {{.State.ExitCode}} {{.Id}}", job))
	if err != nil || res.Exit != 0 {
		return "", "", err
	}
	f := strings.Fields(res.Stdout)
	if len(f) < 2 {
		return "", "", nil
	}
	if id = job; len(f) > 2 {
		id = f[2]
	}
	return f[0] + " " + f[1], id, nil
}

// openJobStart starts the job on the installation: its database and a signed-in provider are all it needs.
func openJobStart(ctx context.Context, env Env, name, job, words string, said ...string) (id string, err error) {
	m := env.Images
	if err := m.Check(); err != nil {
		return "", err
	}
	if m.Primary.Name == "" {
		return "", errNoProvider
	}
	// Under the upgrade's lock, with the journal read under it: an upgrade or a rollback gets no job beside it.
	unlock, err := holdSwitch(env)
	if err != nil {
		return "", err
	}
	defer unlock()
	if done, err := installed(ctx, env); err != nil {
		return "", err
	} else if !done {
		return "", errors.New("the installation is not finished: run underswell up first")
	}
	if err := startDatabase(ctx, env); err != nil {
		return "", err
	}
	if err := checkSchema(ctx, env); err != nil {
		return "", err
	}
	d, _ := openDocker(env)
	if _, err := openBase(ctx, env, d); err != nil { // the helper that cuts servers off
		return "", err
	}
	spec := openJob(env, name, job, words, said...)
	start := docker(spec.Args()...)
	start.Env = spec.Env() // the words, out of the arguments
	res, err := must(ctx, env.Runner, "start the job", start)
	if openimage.NameTaken(err) { // the console or another terminal started one just now
		return "", errJobTaken
	} else if err != nil {
		return "", err
	}
	if id = strings.TrimSpace(res.Stdout); id == "" {
		id = job
	}
	return id, nil
}

// openJobArgs are the docker arguments that start the job (openimage.Job) on this installation.
func openJobArgs(env Env, name, job, words string, said ...string) []string {
	return openJob(env, name, job, words, said...).Args()
}

// openJob is that job.
func openJob(env Env, name, job, words string, said ...string) openimage.Job {
	m := env.Images
	_, limits := openDocker(env)
	p := m.primary()
	rec, _, _ := loadOpenRecord(env, name) // without a record the job takes the folder that the image names
	var extras []openimage.JobRuntime
	for _, x := range m.extras() {
		extras = append(extras, openimage.JobRuntime{Name: x.Name, Identity: x.Identity, Proxy: x.Proxy})
	}
	return openimage.Job{Folder: rec.Folder, Name: job, Project: name, Words: words, Said: said, Network: "container:" + netContainer, Socket: env.Socket,
		Secrets: "uw-secrets", SecretsDir: secretsDir, App: m.App, Runtime: p.Name, Model: unitModel[p.Name], Identity: p.Identity, Proxy: p.Proxy,
		Extras: extras, CPUs: limits.CPUs, Memory: limits.Memory}
}

var errJobTaken = errors.New("a job is already working on this project")

var errNoProvider = errors.New("no provider is signed in: run underswell login codex (or claude) first")

// openDaemon is the docker command of the installation as openimage asks for it.
func openDaemon(env Env) openimage.Command {
	return func(ctx context.Context, args ...string) (string, error) {
		res, err := must(ctx, env.Runner, "ask Docker", docker(args...))
		return res.Stdout, err
	}
}

// openFollow starts the job when start is set and none runs, shows its lines until it ends, and ends with the
// screen of the running project, or with the agent's question. words are what the user says to the agent: while a
// job works they wait for its end, and the next job is started here with what waits. Ctrl-C ends only the
// following. Without start it shows the job as it is, and what waits.
func openFollow(ctx context.Context, std IO, env Env, name string, start bool, words string) (failed error) {
	job, do := openJobName(env, name), openDaemon(env)
	if !start {
		return openShow(ctx, std, env, name)
	}
	if err := openimage.TooLong(openimage.FromHost, words); words != "" && err != nil {
		return err
	}
	if err := openimage.Free(ctx, do, job, job); err != nil {
		return err
	}
	stopped, err := openimage.Held(ctx, do, job)
	if err != nil {
		return err
	}
	stays, sent, mine, unhanded := "", false, "", true // unhanded: no job was given the words of this command
	defer func() {
		if stays != "" {
			failed = openimage.Stays(failed, stays)
		}
		switch {
		case sent && unhanded && errors.As(failed, new(notHanded)):
			failed = openimage.NotGiven(failed)
		case sent:
			failed = openimage.Unsure(failed, name)
		}
	}()
	if err := openimage.Release(ctx, do, job); err != nil {
		return err
	}
	if stopped {
		stays = "the Stop that you pressed no longer holds"
	}
	var said []openimage.Message
	if words != "" {
		sent = true // the volume of the words is asked for
		m, err := openimage.KeepSaid(ctx, do, job, openimage.FromHost, words)
		if err != nil {
			return err
		}
		said, mine = []openimage.Message{m}, m.ID
	}
	for {
		err := openRound(ctx, std, env, name, said)
		if ctx.Err() != nil || (err != nil && !goesOn(err)) {
			return err
		}
		stays = "what the job did stays"
		waiting, werr := openPending(ctx, env, name)
		if werr != nil || len(waiting) == 0 {
			return errors.Join(err, werr)
		}
		for _, m := range waiting {
			if m.Noticed {
				fmt.Fprintf(std.Stdout, "a message %d bytes long is over the limit and is kept whole: read it with "+
					"underswell project status %s or on the project's page\n", len(m.Words), name)
			}
		}
		if held, herr := openimage.Held(ctx, do, job); herr != nil || held {
			return errors.Join(err, herr)
		}
		// Still working: the following ended and the job did not.
		state, id, serr := openJobState(ctx, env, job)
		if serr != nil || strings.HasPrefix(state, "running ") {
			return errors.Join(err, serr)
		}
		// What that job was already given waits for the user's next message or start.
		var given []string
		if state != "" {
			given, serr = openimage.Carried(ctx, do, id)
		}
		// Still waiting and not in that job's hands: a refusal from here on did not hand them over.
		unhanded = state != "" && !slices.Contains(given, mine) &&
			slices.ContainsFunc(waiting, func(m openimage.Message) bool { return m.ID == mine })
		if serr != nil || !openimage.News(waiting, given) {
			return errors.Join(err, serr)
		}
		if err != nil {
			sayFailed(std, err)
		}
		fmt.Fprintln(std.Stdout, "going on with what you said")
		said = nil
	}
}

// openShow is "project status".
func openShow(ctx context.Context, std IO, env Env, name string) error {
	job := openJobName(env, name)
	state, id, err := openJobState(ctx, env, job)
	if err != nil {
		return err
	}
	waiting, err := openPending(ctx, env, name)
	if err != nil {
		return err
	}
	var given []string // a working job's words are in its hands, not waiting
	if strings.HasPrefix(state, "running ") {
		if given, err = openimage.Carried(ctx, openDaemon(env), id); err != nil {
			return err
		}
	}
	for _, m := range waiting {
		if m.Kept() || !slices.Contains(given, m.ID) {
			how := "waiting for the agent:"
			if m.Kept() { // an earlier release may have given it
				how = "kept, over the limit for one message:"
			}
			fmt.Fprintln(std.Stdout, how, m.Words)
		}
	}
	switch {
	case state == "":
		fmt.Fprintln(std.Stdout, "no job of "+name+"; to get it running: underswell project open "+name)
		return nil
	case strings.HasPrefix(state, "running "):
		fmt.Fprintln(std.Stdout, "status: running")
	default:
		fmt.Fprintln(std.Stdout, "status: ended ("+state+")")
	}
	_, err = env.Attach(ctx, docker("logs", id))
	return err
}

// openPending are the messages that the project's newest image does not hold.
func openPending(ctx context.Context, env Env, name string) ([]openimage.Message, error) {
	job, do := openJobName(env, name), openDaemon(env)
	waiting, err := openimage.Waiting(ctx, do, job)
	if err != nil || len(waiting) == 0 {
		return nil, err
	}
	had, err := openImagesOf(ctx, env, name)
	if err != nil || len(had) == 0 {
		return waiting, err
	}
	return openimage.Pending(ctx, do, job, had[len(had)-1].ID)
}

// notHanded is a refusal to start the next job: no job was given what waits.
type notHanded struct{ error }

func (n notHanded) Unwrap() error { return n.error }

// openBegin removes the ended job and starts the next with what waits; errJobTaken: another one was started just
// now, and what waits stays. The messages stay until an image holds them.
func openBegin(ctx context.Context, env Env, name, job, state, id string) (string, error) {
	waiting, err := openPending(ctx, env, name)
	if err != nil {
		return "", err
	}
	// Looked at before the earlier job goes.
	if env.Images, err = chooseRuntimes(ctx, IO{Stdout: io.Discard}, env); err != nil {
		return "", notHanded{err}
	}
	if env.Images.Primary.Name == "" { // nobody to start the next with: the ended job stays, with its log
		return "", notHanded{errNoProvider}
	}
	// Looked at again: the job that ended just now may have left a refused container that stays.
	if err := openimage.ReleaseRefused(ctx, openDaemon(env), job); err != nil {
		return "", notHanded{err}
	}
	if state != "" {
		if _, err := must(ctx, env.Runner, "remove the earlier job", docker("rm", "--force", id)); err != nil {
			return "", err
		}
	}
	words, taken := openimage.Join(waiting)
	var said []string
	for _, m := range taken {
		said = append(said, m.ID)
	}
	return openJobStart(ctx, env, name, job, words, said...)
}

// openRound follows one job to its end, and starts it when none runs. said is the message of this command.
func openRound(ctx context.Context, std IO, env Env, name string, said []openimage.Message) error {
	job, back := openJobName(env, name), "underswell project status "+name
	state, id, err := openJobState(ctx, env, job)
	if err != nil { // as below: the user reads why and says it again
		return openimage.Undo(ctx, openDaemon(env), err, said...)
	}
	running := strings.HasPrefix(state, "running ")
	if !running {
		id, err = openBegin(ctx, env, name, job, state, id)
		if errors.Is(err, errJobTaken) {
			if state, id, err = openJobState(ctx, env, job); err == nil && state == "" {
				err = errJobTaken
			}
			running = true
		}
		if err != nil {
			// The user reads why and says it again: kept too, it would be said twice.
			gone := openimage.Drop(ctx, openDaemon(env), said...)
			var kept notHanded
			if gone != nil && errors.As(err, &kept) { // it may still reach an agent
				err = kept.error
			}
			return errors.Join(err, gone)
		}
	}
	if running && len(said) > 0 {
		fmt.Fprintln(std.Stdout, "the agent is working; what you said waits and goes to it when this job ends")
	}
	if env.unlockWizard != nil {
		env.unlockWizard() // the following changes nothing of the installation
	}
	fmt.Fprintln(std.Stdout, "working; Ctrl-C leaves it running, come back with: "+back)
	if _, err := env.Attach(ctx, docker("logs", "--follow", id)); err != nil && ctx.Err() == nil {
		return err
	}
	if ctx.Err() == nil {
		state, _, err = jobStateAt(ctx, env, id)
		if err != nil {
			return err
		}
	}
	switch {
	case ctx.Err() != nil || strings.HasPrefix(state, "running "):
		fmt.Fprintln(std.Stdout, "it keeps running; come back with: "+back)
		return nil
	case state != "exited 0":
		// A refused turn that could not be set apart says itself what to do first.
		if said, err := must(ctx, env.Runner, "read how the job ended", docker("logs", "--tail=20", id)); err != nil || !strings.Contains(said.Stdout+said.Stderr, openimage.NotApart) {
			fmt.Fprintln(std.Stdout, "to go on from where it stopped: underswell project open "+name)
		}
		return nil
	}
	res, err := must(ctx, env.Runner, "read the job's result", docker("logs", "--tail=1", id))
	if err != nil {
		return err
	}
	// The job writes to its standard error.
	image, ran := strings.CutPrefix(strings.TrimSpace(res.Stdout+res.Stderr), openimage.ResultLine)
	if !ran { // the job ended with a question, the last thing that its lines say
		if !typing(env) {
			fmt.Fprintf(std.Stdout, "answer with: underswell project say %s \"...\"\n", name)
		}
		return nil
	}
	if running { // only who started a job starts its result: two starts of one project remove each other's
		fmt.Fprintln(std.Stdout, "this job was started elsewhere, which starts its result; if that was left: underswell project run "+name)
		return openKept(ctx, std, env, name, nil)
	}
	// Registered also when not everything runs: the screen of the run says what does not.
	return openKept(ctx, std, env, name, openStart(ctx, std, env, name, image))
}

// openKept registers what the job made; without an error it ends with the word to synchronise and the next step.
func openKept(ctx context.Context, std IO, env Env, name string, shown error) error {
	err := errors.Join(shown, openRegister(ctx, std, env, name))
	if err == nil {
		fmt.Fprintln(std.Stdout, "if the agent saved changes in your folder, on the branch that you added, run underswell project sync before you create a task")
		projectNext(ctx, std, env)
	}
	return err
}

// openStop ends a running job, which keeps its work and removes its containers, and then the running project.
func openStop(ctx context.Context, std IO, env Env, name string) error {
	d, _ := openDocker(env)
	job := openJobName(env, name)
	state, id, err := openJobState(ctx, env, job)
	if err != nil {
		return err
	}
	// The project that runs now: a later one of the same name is not this stop's.
	running, err := d.RunContainer(ctx, openDaemon(env), name)
	if err != nil {
		return err
	}
	// Before the job ends: what waits is not started by itself after a Stop.
	if err := openimage.Hold(ctx, openDaemon(env), job); err != nil {
		return err
	}
	if strings.HasPrefix(state, "running ") {
		if _, err := must(ctx, env.Runner, "stop the job", docker("stop", "--time="+openimage.JobStopSeconds, id)); err != nil {
			return err
		}
	}
	// Kept, with what was typed into it: project run starts it again.
	if err := openimage.EndSeen(ctx, openDaemon(env), running); err != nil {
		return err
	}
	// The last containers can still be going away (one with --rm removes itself after it ended): asked for some seconds.
	for i := 0; !openimage.DropNetwork(ctx, openDaemon(env), d.NetworkName(name)) && i < 20 && ctx.Err() == nil; i++ {
		time.Sleep(250 * time.Millisecond)
	}
	had, err := openImagesOf(ctx, env, name)
	if n := len(had); n > 0 && had[n-1].On != "" {
		fmt.Fprintln(std.Stdout, "stopped here; programs that the project started on "+had[n-1].On+" may go on there")
	}
	return err
}
