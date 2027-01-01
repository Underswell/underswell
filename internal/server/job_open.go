package server

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"underswell/internal/engine"
	"underswell/internal/models"
	"underswell/internal/opendiscover"
	"underswell/internal/openimage"
	talk "underswell/internal/openwords"
	"underswell/internal/sandbox"
	"underswell/internal/storage"
)

// openJobOptions is what --open-job needs beyond the runtimes' flags. A limit that was not given is not the
// server's default: the project's container then has all the CPUs and openimage's memory.
func (o *Options) openJobOptions(fs *flag.FlagSet) error {
	given := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
	if !given["sandbox-cpus"] {
		o.Limits.CPUs = ""
	}
	if !given["sandbox-memory"] {
		o.Limits.Memory = ""
	}
	if !given["max-turns"] {
		o.MaxTurns = engine.MaxTurnsCap()
	}
	if o.ReaderPasswordFile == "" || o.IdentityImage == "" || o.ProxyImage == "" {
		return fmt.Errorf("--open-job needs --pg-reader-password-file, --identity-image and --proxy-image")
	}
	if err := o.Runtime.ValidateModel(o.Model); err != nil {
		return fmt.Errorf("--model: %w", err)
	}
	return checkMaxTurns(o.MaxTurns)
}

// openJob gets one open project running. The command starts it in a container of its own with the
// application's mounts: its lines are that container's log, and the project's images are its state. It takes
// no engine lock and no execution slot, and needs no registered project.
func openJob(ctx context.Context, o Options, d openimage.Docker, out io.Writer) error {
	conn, err := o.conn(storage.RoleReader, o.ReaderPasswordFile)
	if err != nil {
		return err
	}
	pool, err := storage.Connect(ctx, conn, storage.SchemaName)
	if err != nil {
		return err
	}
	defer pool.Close()
	reads, err := storage.NewReaderDB(ctx, pool)
	if err != nil {
		return err
	}
	current, err := reads.SettledReader().CurrentAssignment(ctx)
	if err != nil {
		return err
	}
	var sounder models.Entry // none: the unit's model
	for _, e := range current.Entries {
		if (models.Key{Product: e.Product, Role: e.Role}) == (models.Key{Product: "sounder", Role: "sounder"}) {
			sounder = e
		}
	}
	checker, err := sandbox.NewMountChecker()
	if err != nil {
		return err
	}
	cfg := engine.Config{Docker: sandbox.CLI{}, Streamer: engine.DockerLogs{}, Checker: checker, Log: out,
		Runtime: o.Runtime, IdentityImage: o.IdentityImage, ProxyImage: o.ProxyImage, Model: o.Model,
		Instance: o.Instance, MaxTurns: o.MaxTurns, Extra: o.Extras()}
	eng := engine.OpenEngine(cfg)
	agent := jobAgent(o, eng, sounder)
	agent.Usage = func(u json.RawMessage) { fmt.Fprintf(out, "model usage: %s\n", u) }
	agent.Live = liveLines(out)
	d.Folder = o.OpenFolder
	words, err := openimage.ReadSaid(os.Getenv(openimage.SayEnv))
	if err != nil {
		return err // before any message is written as told: the originals stay
	}
	return discoverOpen(ctx, d, openimage.Limits{CPUs: o.Limits.CPUs, Memory: o.Limits.Memory}, o.OpenJob, words, o.OpenSaid, agent, out)
}

// The loop and the commit: what discoverOpen gives them can be watched.
var (
	discover = opendiscover.Discover
	saveGit  = openimage.Docker.SaveGit
)

// jobAgent is the agent of this job's turns: it serves only who has signed in, as the server told the job.
func jobAgent(o Options, eng *engine.Engine, sounder models.Entry) engine.OpenAgent {
	return engine.OpenAgent{Engine: eng, Project: o.OpenJob, Entry: sounder, SignedIn: o.SignedIn, Words: new(string)}
}

// discoverOpen is piece C's loop from the project's newest image: one line for every step, then what
// Underswell says of the result. A project that does not run is a result, not an error.
func discoverOpen(ctx context.Context, d openimage.Docker, limits openimage.Limits, project, words, said string, agent opendiscover.Agent, out io.Writer) error {
	if a, ok := agent.(engine.OpenAgent); ok { // what the turn says itself is in the person's language
		a.Lang = talk.LanguageOf(words)
		agent = a
	}
	if words == "" && said != "" {
		return errors.New("this job was given messages without their words: nothing was done, and they wait")
	}
	prefix := d.Prefix
	if prefix == "" {
		prefix = "uw-open-"
	}
	container := prefix + "attempt-" + project
	left, err := d.Recover(ctx, container, project, engine.TurnContainers(project)...)
	if err != nil {
		return err
	}
	if left != "" {
		fmt.Fprintln(out, "kept the work that an earlier job left in its container: "+left)
	}
	from, err := d.Latest(ctx, project)
	if err != nil {
		return err
	}
	d.Say = func(line string) { fmt.Fprintln(out, line) }
	machine := ""
	if from.On != "" {
		machine = opendiscover.OnMachine(project, from.System)
	}
	var box opendiscover.Box = opendiscover.Images{Docker: d, Project: project, Limits: limits}
	asked := words // whether the user said something, also when the image has these words already
	var ids []string
	if said != "" {
		if words, ids, err = notTold(ctx, d, project, from.ID, words, strings.Split(said, ",")); err != nil {
			return err
		}
	}
	if len(ids) > 0 {
		// Before any message is written as told: with no one to hear them they stay waiting.
		if a, ok := agent.(interface{ Served() error }); ok {
			if err := a.Served(); err != nil {
				return fmt.Errorf("%w; what you said waits", err)
			}
		}
		box = &telling{Box: box, docker: d, ids: ids}
	}
	found, err := discover(ctx, opendiscover.Config{
		Box:   box,
		Agent: agent, Container: container, RealServices: from.Real, Words: words, Machine: machine,
		Say: func(step, _ string) { fmt.Fprintln(out, step) },
	}, from.ID)
	var stuck opendiscover.Refusal
	if errors.As(err, &stuck) && stuck.Failed != nil { // the next job would take that container for unfinished work
		own, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cancel()
		if held := openimage.HoldRefused(own, d.Output, openimage.JobName(d.Prefix, project), stuck.Container); held != nil {
			return fmt.Errorf("%w What waits could not be kept back (%v): do not open the project before you have settled this.", err, held)
		}
		return fmt.Errorf("%w What waits does not start by itself: say what to do when you have settled this.", err)
	}
	if errors.As(err, new(opendiscover.Unsaved)) || errors.As(err, new(opendiscover.Refusal)) {
		return err // also of a stopped job: the user must know where the work is
	}
	if ctx.Err() != nil {
		for _, p := range found.Problems { // what could not be read or cleaned is told also after a stop
			fmt.Fprintln(out, "an agent's turn did not end well:", p)
		}
		return fmt.Errorf("stopped before the end; to go on from the newest image: underswell project open %s", project)
	}
	if err != nil {
		return err
	}
	fmt.Fprint(out, found.Text())
	if found.Asked == "" { // the command starts this version: the job's last line names it
		image := found.Image
		if proved(found) {
			folder := d.Folder
			if folder == "" { // a job of the console
				folder = d.FolderOf(ctx, image)
			}
			if folder == "" {
				fmt.Fprintf(out, "not saved in Git: Underswell does not know the folder of this project yet; run once in a terminal: underswell project open %s\n", project)
			} else {
				next, lines := saveGit(d, ctx, project, image, folder, asked)
				image = next
				for _, line := range lines {
					fmt.Fprintln(out, line)
				}
			}
		}
		fmt.Fprintln(out, openimage.ResultLine+image)
	}
	return nil
}

// notTold are the words and IDs of this job without the messages that the image holds: an earlier job's
// container, kept as an image just now, may have them already.
func notTold(ctx context.Context, d openimage.Docker, project, image, words string, ids []string) (string, []string, error) {
	told, err := openimage.Told(ctx, d.Output, image)
	if err != nil {
		return "", nil, fmt.Errorf("reading which messages the project's image holds: %w", err)
	}
	held := func(id string) bool { return slices.Contains(told, id) }
	if !slices.ContainsFunc(ids, held) {
		return words, ids, nil
	}
	waiting, err := openimage.Waiting(ctx, d.Output, openimage.JobName(d.Prefix, project))
	if err != nil {
		return "", nil, err
	}
	var rest []openimage.Message
	for _, m := range waiting {
		// A notice stands in ids for the message that it is about.
		notice := m.ID + openimage.NoticedMark
		if !held(m.ID) && (slices.Contains(ids, m.ID) || slices.Contains(ids, notice) && !held(notice)) {
			rest = append(rest, m)
		}
	}
	words, taken := openimage.Join(rest)
	left := []string{}
	for _, m := range taken {
		left = append(left, m.ID)
	}
	return words, left, nil
}

// telling writes, with the first words that reach the conversation, which messages of the user they are.
type telling struct {
	opendiscover.Box
	docker openimage.Docker
	ids    []string
	told   bool
}

func (b *telling) Talk(ctx context.Context, container, more string) (string, error) {
	talk, err := b.Box.Talk(ctx, container, more)
	if err == nil && more != "" && !b.told {
		err = b.docker.Tell(ctx, container, b.ids)
		b.told = err == nil
	}
	return talk, err
}

// proved says whether Underswell's own repeat showed the project running: only such a turn is committed.
func proved(r opendiscover.Result) bool {
	return r.Passed && !r.Older // as the check decided it, never as the words of the report read
}

// liveLines writes what the model says and runs into the job's log, one line each (openimage.Said, Ran).
func liveLines(out io.Writer) func(says bool, text string) {
	return func(says bool, text string) {
		if says {
			fmt.Fprintln(out, openimage.SaysLine+openimage.Said(text))
		} else {
			fmt.Fprintln(out, openimage.RunsLine+openimage.Ran(text))
		}
	}
}
