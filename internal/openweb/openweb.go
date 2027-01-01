// Package openweb is what the console does with an open project: the same conversation and the same job as
// `underswell project say`, from inside the application's container.
package openweb

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"underswell/internal/openimage"
)

// The states of a project.
const (
	Working = "working"
	Asks    = "asks"
	Runs    = "runs"
	Down    = "does-not-run"
	// Unchecked: its container runs, and no start of Underswell's has said what of it works.
	Unchecked = "started-not-checked"
	// Unknown: what it does could not be told; the page of the project says why.
	Unknown = "unknown"
)

// Who of an entry of the conversation.
const (
	User       = "user"
	Agent      = "agent"
	Question   = "question"
	Underswell = "underswell"
)

var ErrNoProject = errors.New("there is no open project of that name")

// Project is one line of the list.
type Project struct {
	Name    string `json:"name"`
	State   string `json:"state"`
	Address string `json:"address"` // of the running project, "" when there is none
	// Registered says that it is the installation's active project, so that Underswell's tasks can change it.
	Registered bool `json:"registered"`
	// Machine is where its commands run, on the list alone: "" for this server.
	Machine string `json:"machine"`
	// Example is what project.json gives for a new task's form; nil: none.
	Example *Example `json:"example"`
}

// Example is the file and name of one that passes, as /uw/project.json writes them.
type Example struct {
	File string `json:"file"`
	Name string `json:"name"`
}

// Entry is one thing that was said.
type Entry struct {
	Who  string `json:"who"`
	Text string `json:"text"`
	// By is who said the words of a User: a user name, openimage.FromHost, or absent when nobody is known.
	By string `json:"by,omitempty"`
}

// Conversation is one project with what was said about it.
type Conversation struct {
	Project
	NoMachine *string `json:"machine,omitempty"` // always nil: it hides the list's field

	Question string   `json:"question"` // what the agent asks now, "" when it asks nothing
	Entries  []Entry  `json:"entries"`
	Lines    []string `json:"lines"`   // of the last job, and of the start after it
	Waiting  []string `json:"waiting"` // what the user said that no job has taken yet, oldest first
	// WaitingBy is who said each of Waiting, at the same place; "" when nobody is known.
	WaitingBy []string `json:"waiting_by"`
	Says      []string `json:"says"` // the agent's messages of the turn it works on
	Runs      string   `json:"runs"` // the last command of that turn, "" when none
}

// Service acts on the open projects of the daemon.
type Service struct {
	Docker     openimage.Docker
	Run        context.Context                              // the server's: ends what goes on after a request
	Job        func(context.Context) (openimage.Job, error) // the job of this installation, without name and project
	Registered string                                       // the active open project, "" when none
	Machine    func(openimage.Image) string                 // the name of an image's machine; nil: none is shown
	Log        *slog.Logger

	mu       sync.Mutex
	projects sync.Map // of *sync.Mutex
	follows  map[string]*follow
	screens  map[string]screen
	talks    map[string]string // by image, which never changes
	examples map[string]asked
	alone    map[string]bool // the projects that are taken (Alone)
}

// asked is what one reading of an image gave, nil for none, and when.
type asked struct {
	example *Example
	at      time.Time
}

type follow struct{ cancel context.CancelFunc }

// screen is what the start after a job said; job is the creation time of that job.
type screen struct {
	job   string
	lines []string
}

var projectName = regexp.MustCompile("^[a-z0-9]+(-[a-z0-9]+)*$") // what installcli makes of a folder's name

// askLimit ends the questions to Docker of one holding of s.mu: one that hangs would hold the messages and the
// Stop of every project. What removes and starts a job has no limit.
var askLimit = time.Minute

// job is what the daemon says of a project's job; created "" is none.
type job struct {
	id, status, created, words string
	exit                       int
	former                     bool     // an earlier release started it: words are not entries
	said                       []string // the IDs of the messages that words are made of
}

func (s *Service) job(ctx context.Context, name string) (job, error) {
	container := openimage.JobName(s.Docker.Prefix, name)
	// A list first: "there is none" and "the daemon does not answer" are different things.
	id, err := openimage.Container(ctx, s.Docker.Output, container)
	if err != nil || id == "" {
		return job{}, err
	}
	return s.jobAt(ctx, container)
}

// jobAt reads one job's container, by its name or its ID.
func (s *Service) jobAt(ctx context.Context, container string) (job, error) {
	var in struct {
		Id      string
		Created string
		State   struct {
			Status   string
			ExitCode int
		}
		Config struct{ Cmd, Env []string }
	}
	if err := s.inspect(ctx, container, &in); err != nil {
		return job{}, err
	}
	j := job{id: in.Id, status: in.State.Status, created: in.Created, exit: in.State.ExitCode}
	if j.id == "" {
		j.id = container
	}
	for _, v := range in.Config.Env {
		if words, ok := strings.CutPrefix(v, openimage.SayEnv+"="); ok {
			j.words, _ = openimage.ReadSaid(words) // one that cannot be read shows nothing: the job says why it failed
		} else if words, ok := strings.CutPrefix(v, openimage.FormerSayEnv+"="); ok {
			j.words, j.former = words, true
		}
	}
	j.said = openimage.Given(in.Config.Cmd)
	return j, nil
}

func (s *Service) inspect(ctx context.Context, container string, into any) error {
	out, err := s.Docker.Output(ctx, "inspect", "--type=container", "--format", "{{json .}}", container)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(out), into)
}

func (s *Service) following(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.follows[name] != nil
}

// talk is the conversation of an image, read once.
// told are the IDs of the messages that the image holds; an image never changes, so they are read once.
func (s *Service) told(ctx context.Context, image string) ([]string, error) {
	s.mu.Lock()
	text, ok := s.talks["said "+image]
	s.mu.Unlock()
	if !ok {
		ids, err := openimage.Told(ctx, s.Docker.Output, image)
		if err != nil {
			return nil, err
		}
		text = strings.Join(ids, " ")
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.talks == nil || len(s.talks) >= 64 {
			s.talks = map[string]string{}
		}
		s.talks["said "+image] = text
	}
	return strings.Fields(text), nil
}

// pending are the messages that the project's newest image does not hold.
func (s *Service) pending(ctx context.Context, name string) ([]openimage.Message, error) {
	job := openimage.JobName(s.Docker.Prefix, name)
	waiting, err := openimage.Waiting(ctx, s.Docker.Output, job)
	if err != nil || len(waiting) == 0 {
		return nil, err
	}
	images, err := s.Docker.Of(ctx, name)
	if err != nil || len(images) == 0 {
		return waiting, err
	}
	return openimage.Pending(ctx, s.Docker.Output, job, images[len(images)-1].ID)
}

func (s *Service) talk(ctx context.Context, image string) (string, error) {
	s.mu.Lock()
	talk, ok := s.talks[image]
	s.mu.Unlock()
	if ok {
		return talk, nil
	}
	talk, err := s.Docker.Conversation(ctx, image)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.talks == nil || len(s.talks) >= 64 {
		s.talks = map[string]string{}
	}
	s.talks[image] = talk
	return talk, nil
}

// exampleWait is how long a page waits for a docker that hangs before it says nothing of the example.
var exampleWait = 5 * time.Second

// example is the image's example, read once: an image never changes. None is asked for again after a minute: the
// reading may have failed.
func (s *Service) example(ctx context.Context, image string) *Example {
	s.mu.Lock()
	last, ok := s.examples[image]
	s.mu.Unlock()
	if ok && (last.example != nil || time.Since(last.at) < time.Minute) {
		return last.example
	}
	read, stop := context.WithTimeout(ctx, exampleWait)
	defer stop()
	c, err := s.Docker.Commands(read, image)
	if ctx.Err() != nil {
		return nil // a reader that left says nothing of the image
	}
	var e *Example
	if err == nil && len(c.Example) == 2 {
		e = &Example{File: c.Example[0], Name: c.Example[1]}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.examples == nil || len(s.examples) >= 1024 {
		s.examples = map[string]asked{}
	}
	if kept := s.examples[image].example; kept != nil {
		return kept // another reader found it meanwhile
	}
	s.examples[image] = asked{e, time.Now()}
	return e
}

// running says whether the project's container runs, and what its start saw of it, nil when nothing is recorded.
func (s *Service) running(ctx context.Context, name string) (bool, *openimage.Seen) {
	prefix := s.Docker.Prefix
	if prefix == "" {
		prefix = "uw-open-"
	}
	container := prefix + "app-" + name
	var in struct {
		Id    string
		State struct{ Running bool }
	}
	if s.inspect(ctx, container, &in) != nil || !in.State.Running {
		// One that an earlier release started.
		if s.inspect(ctx, prefix+"run-"+name, &in) != nil || !in.State.Running {
			return false, nil
		}
	}
	if seen, found := s.Docker.Seen(ctx, in.Id); found {
		return true, &seen
	}
	return true, nil
}

var prefixes = []struct{ prefix, who string }{
	{"the user: ", User}, {"the agent asks: ", Question}, {"the agent: ", Agent}, {"Underswell's repeat:", Underswell},
}

// speaker is the start of an entry of the form that begins at openimage.FormMark.
var speaker = openimage.FormSpeaker

// parse reads a conversation: a line that begins with who speaks starts an entry, every other line goes on with it.
// Up to the first openimage.FormMark the lines are read as earlier releases wrote them, where nobody is ever named;
// after it by the form that names the user and moves the further lines of an entry in by two spaces.
func parse(talk string) []Entry {
	entries := []Entry{}
	marked, bare := false, false // bare: a head of Underswell's with no words, whose line's end is its own
next:
	for _, line := range strings.Split(strings.TrimRight(talk, "\n"), "\n") {
		if line == openimage.FormMark {
			marked = true
			continue
		}
		if !marked {
			for _, p := range prefixes {
				if rest, ok := strings.CutPrefix(line, p.prefix); ok {
					entries = append(entries, Entry{Who: p.who, Text: strings.TrimSpace(rest)})
					continue next
				}
			}
		} else if m := speaker.FindStringSubmatch(line); m != nil {
			e := Entry{Who: User, Text: line[len(m[0]):], By: m[2]} // the user's first spaces are the user's
			switch m[1] {
			case "the agent asks":
				e.Who = Question
			case "the agent":
				e.Who = Agent
			case openimage.UnderswellsRepeat, openimage.UnderswellsNotice:
				e.Who = Underswell
			}
			entries, bare = append(entries, e), e.Who == Underswell && e.Text == ""
			continue
		} else {
			line = strings.TrimPrefix(line, "  ")
		}
		switch n := len(entries); {
		case n > 0 && marked && !bare: // the blank lines of an entry are its own
			entries[n-1].Text += "\n" + line
		case n > 0:
			entries[n-1].Text, bare = strings.TrimPrefix(entries[n-1].Text+"\n"+line, "\n"), false
		case line != "":
			entries = append(entries, Entry{Who: Underswell, Text: line})
		}
	}
	return entries
}

// read is the project's conversation and state from its images, its job and its run container.
func (s *Service) read(ctx context.Context, name string, images []openimage.Image) (Conversation, job, error) {
	c := Conversation{Project: Project{Name: name, Registered: name == s.Registered}, Lines: []string{}, Waiting: []string{}, WaitingBy: []string{}, Says: []string{}}
	// Before the job: a message that a job takes meanwhile is then seen twice for a moment, never not at all.
	waiting, err := openimage.Waiting(ctx, s.Docker.Output, openimage.JobName(s.Docker.Prefix, name))
	if err != nil {
		return c, job{}, err
	}
	j, err := s.job(ctx, name)
	if err != nil {
		return c, j, err
	}
	newest := images[len(images)-1]
	var told []string
	if len(waiting) > 0 || len(j.said) > 0 {
		if told, err = s.told(ctx, newest.ID); err != nil {
			return c, j, err
		}
	}
	held := func(id string) bool { return slices.Contains(told, id) }
	for _, m := range waiting {
		if m.Kept() || !held(m.ID) && !slices.Contains(j.said, m.ID) {
			c.Waiting, c.WaitingBy = append(c.Waiting, m.Words), append(c.WaitingBy, m.By)
		}
	}
	talk, err := s.talk(ctx, newest.ID)
	if err != nil {
		return c, j, err
	}
	c.Entries = parse(talk)
	// The words that started a job are in no image until its first turn ends.
	if j.words != "" && slices.ContainsFunc(j.said, func(id string) bool { return !held(id) }) {
		if j.former {
			// Known limit: a job of the version before, cut in the middle across an upgrade, may show a message twice.
			c.Entries = append(c.Entries, parse("the user: "+j.words)...)
		} else {
			// One entry for each message, in the order of its ID: only those that no image has. The image's own
			// entry and its receipt are two writes, as before: a job cut between them gives that message again.
			for i, e := range parse(openimage.FormMark + "\n" + j.words) {
				if i >= len(j.said) || !held(j.said[i]) {
					c.Entries = append(c.Entries, e)
				}
			}
		}
	}
	runs := newest // what a new task runs in, as openimage's Newest: the newest that passed, or else the newest
	for _, i := range slices.Backward(images) {
		if i.Passed {
			runs = i
			break
		}
	}
	c.Example = s.example(ctx, runs.ID)
	running, seen := s.running(ctx, name)
	if seen != nil {
		c.Address = seen.Address
	}
	var last Entry
	if n := len(c.Entries); n > 0 {
		last = c.Entries[n-1]
	}
	switch {
	case j.status == "running" || s.following(name):
		c.State = Working
	case last.Who == Question:
		c.State, c.Question = Asks, last.Text
	case running && (seen == nil || seen.Older):
		c.State = Unchecked
	case running && seen.Up:
		c.State = Runs
	default:
		c.State = Down
	}
	return c, j, nil
}

// List are the open projects of this machine, by name.
func (s *Service) List(ctx context.Context) ([]Project, error) {
	images, err := s.Docker.Projects(ctx)
	if err != nil {
		return nil, err
	}
	list := []Project{}
	for _, name := range slices.Sorted(maps.Keys(images)) {
		if !projectName.MatchString(name) {
			continue
		}
		c, _, err := s.read(ctx, name, images[name])
		// A refusal is of one project: its own page says why, the others are listed as they are.
		if no := (*openimage.Refused)(nil); errors.As(err, &no) {
			c.Project, err = Project{Name: name, State: Unknown, Registered: name == s.Registered}, nil
		}
		if err != nil {
			return nil, err
		}
		if s.Machine != nil {
			c.Project.Machine = s.Machine(images[name][len(images[name])-1])
		}
		list = append(list, c.Project)
	}
	return list, nil
}

func (s *Service) images(ctx context.Context, name string) ([]openimage.Image, error) {
	if !projectName.MatchString(name) {
		return nil, ErrNoProject
	}
	all, err := s.Docker.Of(ctx, name)
	if err != nil {
		return nil, err
	}
	if len(all) == 0 {
		return nil, ErrNoProject
	}
	return all, nil
}

// Get is one project's conversation.
func (s *Service) Get(ctx context.Context, name string) (Conversation, error) {
	images, err := s.images(ctx, name)
	if err != nil {
		return Conversation{}, err
	}
	c, j, err := s.read(ctx, name, images)
	if err != nil || j.created == "" {
		return c, err
	}
	logs, err := s.Docker.Logs(ctx, j.id, 200)
	if err != nil {
		return c, err
	}
	c.Lines = jobLines(logs)
	if c.State == Working {
		c.Says, c.Runs = live(logs)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if after := s.screens[name]; after.job == j.created {
		c.Lines = append(c.Lines, after.lines...)
	}
	return c, nil
}

// jobLines are the job's lines that are Underswell's own: what the agent says is in the conversation.
func jobLines(logs string) []string {
	lines := []string{}
	for _, line := range strings.Split(strings.TrimRight(logs, "\n"), "\n") {
		if line != "" && !slices.ContainsFunc([]string{"model usage: ", openimage.ResultLine, openimage.SaysLine, openimage.RunsLine, "the agent: ", "The agent asks: "},
			func(p string) bool { return strings.HasPrefix(line, p) }) {
			lines = append(lines, line)
		}
	}
	return lines
}

// live is what the running turn says in the job's log. A turn's end puts its last words in the conversation.
func live(logs string) (says []string, runs string) {
	says = []string{}
	for _, line := range strings.Split(logs, "\n") {
		if text, ok := strings.CutPrefix(line, openimage.SaysLine); ok {
			says = append(says, text)
		} else if text, ok := strings.CutPrefix(line, openimage.RunsLine); ok {
			runs = text
		} else if strings.HasPrefix(line, "the agent: ") {
			says, runs = []string{}, ""
		}
	}
	return says, runs
}

// Say keeps the user's words and starts the next job with them, as `underswell project say` does, and runs what
// it ends with. While a job works they wait for its end.
func (s *Service) Say(ctx context.Context, name, by, words string) error {
	if _, err := s.images(ctx, name); err != nil {
		return err
	}
	ctx = context.WithoutCancel(ctx)                     // a job that is half started is worse than one that is started
	if err := openimage.TooLong(by, words); err != nil { // before the Stop is taken away
		return err
	}
	job := openimage.JobName(s.Docker.Prefix, name)
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, askLimit)
	defer cancel()
	if err := openimage.Free(ctx, s.Docker.Output, job, job); err != nil {
		return err
	}
	stopped, err := openimage.Held(ctx, s.Docker.Output, job)
	if err != nil {
		return err
	}
	stays := func(err error) error { // the Stop that is taken away does not come back
		if stopped {
			return openimage.Stays(err, "the Stop that you pressed no longer holds")
		}
		return err
	}
	if err := openimage.Release(ctx, s.Docker.Output, job); err != nil {
		return err
	}
	said, err := openimage.KeepSaid(ctx, s.Docker.Output, job, by, words)
	if err != nil {
		return openimage.Unsure(stays(err), name)
	}
	if err := s.next(ctx, name); err != nil {
		// The page keeps the words of a refused request; kept here too they would be said twice.
		undo, stop := context.WithTimeout(context.WithoutCancel(ctx), askLimit)
		defer stop()
		return openimage.Unsure(stays(openimage.Undo(undo, s.Docker.Output, err, said)), name)
	}
	return nil
}

// Resume goes on with what waits since before the server started.
func (s *Service) Resume(ctx context.Context) {
	images, err := s.Docker.Projects(ctx)
	if err != nil {
		s.Log.Error("open projects: what waits", "error", err.Error())
		return
	}
	for name := range images {
		if projectName.MatchString(name) {
			s.mu.Lock()
			s.goOn(ctx, name)
			s.mu.Unlock()
		}
	}
}

// goOn starts what waits for the project, unless the user pressed Stop; what an ended job was already given waits
// for the user's next message or start. s.mu is held.
func (s *Service) goOn(ctx context.Context, name string) {
	ctx, cancel := context.WithTimeout(ctx, askLimit)
	defer cancel()
	job := openimage.JobName(s.Docker.Prefix, name)
	waiting, err := s.pending(ctx, name)
	held := false
	if err == nil && len(waiting) > 0 {
		last, jobErr := s.job(ctx, name)
		if err = jobErr; err == nil && openimage.News(waiting, last.said) {
			if held, err = openimage.Held(ctx, s.Docker.Output, job); err == nil && !held {
				err = s.next(ctx, name)
			}
		}
	}
	if err != nil {
		s.Log.Error("open project: what waits", "project", name, "error", err.Error())
	}
}

// next gives what waits to a new job, or, while one works, follows that one so as to do so at its end. s.mu is
// held.
func (s *Service) next(ctx context.Context, name string) error {
	if s.follows[name] != nil {
		return nil
	}
	spec, err := s.Job(ctx)
	if err != nil {
		return err
	}
	spec.Name, spec.Project = openimage.JobName(s.Docker.Prefix, name), name
	j, err := s.job(ctx, name)
	if err != nil {
		return err
	}
	if j.status == "running" {
		s.watch(spec, j.id, false)
		return nil
	}
	if s.alone[name] { // what waits stays until the project is given back
		return nil
	}
	waiting, err := s.pending(ctx, name)
	if err != nil || len(waiting) == 0 {
		return err
	}
	// The job that ended just now may have held what waits, after the caller looked.
	if held, err := openimage.Held(ctx, s.Docker.Output, spec.Name); err != nil || held {
		return err
	}
	words, taken := openimage.Join(waiting)
	spec.Words = words
	for _, m := range taken {
		spec.Said = append(spec.Said, m.ID)
	}
	if j.created != "" {
		if _, err := s.Docker.Output(context.WithoutCancel(ctx), "rm", "--force", j.id); err != nil {
			return err
		}
	}
	d := s.Docker
	d.Env = append(slices.Clone(d.Env), spec.Env()...) // the words, out of the arguments
	out, err := d.Output(context.WithoutCancel(ctx), spec.Args()...)
	if openimage.NameTaken(err) { // the terminal started one just now: what waits goes to the one after it
		if j, err = s.job(ctx, name); err == nil && j.status == "running" {
			s.watch(spec, j.id, false)
		}
		return err
	} else if err != nil {
		return err
	}
	id := strings.TrimSpace(out)
	if id == "" {
		id = spec.Name
	}
	s.watch(spec, id, true)
	return nil
}

// watch follows one job; own says that this service started it. s.mu is held.
func (s *Service) watch(spec openimage.Job, id string, own bool) {
	run, cancel := context.WithCancel(s.Run)
	f := &follow{cancel}
	if s.follows == nil {
		s.follows, s.screens = map[string]*follow{}, map[string]screen{}
	}
	s.follows[spec.Project] = f
	go s.follow(run, f, spec, id, own)
}

// follow waits for the job, runs the version that a job of its own ended with, and then goes on with what waits.
func (s *Service) follow(ctx context.Context, f *follow, spec openimage.Job, id string, own bool) {
	defer f.cancel()
	_, waited := s.Docker.Output(ctx, "wait", id)
	err := waited
	if waited == nil && own {
		err = s.start(ctx, spec, id)
	}
	if err != nil && ctx.Err() == nil {
		s.Log.Error("open project", "project", spec.Project, "error", err.Error())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.follows[spec.Project] != f { // stopped
		return
	}
	delete(s.follows, spec.Project)
	if waited == nil && ctx.Err() == nil {
		s.goOn(context.WithoutCancel(ctx), spec.Project)
	}
}

// start waits for the job of that ID, which this service started, and runs its result.
func (s *Service) start(ctx context.Context, spec openimage.Job, id string) error {
	out, err := s.Docker.Output(ctx, "wait", id)
	if err != nil || strings.TrimSpace(out) != "0" {
		return err
	}
	j, err := s.jobAt(ctx, id)
	if err != nil {
		return err
	}
	logs, err := s.Docker.Logs(ctx, id, 1)
	if err != nil {
		return err
	}
	image, ran := strings.CutPrefix(strings.TrimSpace(logs), openimage.ResultLine)
	if !ran { // the job ended with a question
		return nil
	}
	said := &bytes.Buffer{}
	one := s.one(spec.Project)
	one.Lock()
	defer one.Unlock()
	r, err := s.Docker.Run(ctx, spec.Project, openimage.Limits{CPUs: spec.CPUs, Memory: spec.Memory, Image: image}, nil)
	if err != nil {
		fmt.Fprintln(said, "the project could not be started; in a terminal: underswell project run "+spec.Project)
	} else {
		openimage.Screen(said, spec.Project, r)
		for _, note := range r.Notes {
			fmt.Fprintln(said, note)
		}
	}
	// Stopped while it was being started: what this start left is stopped, by its own ID.
	if ctx.Err() != nil && s.Run.Err() == nil && r.Container != "" {
		s.Docker.End(s.Run, r.Container)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.screens[spec.Project] = screen{j.created, strings.Split(strings.TrimRight(said.String(), "\n"), "\n")}
	return err
}

// one is the project's own lock: its starts and stops do not run into each other.
func (s *Service) one(name string) *sync.Mutex {
	m, _ := s.projects.LoadOrStore(name, &sync.Mutex{})
	return m.(*sync.Mutex)
}

// Stop ends the running job, which keeps its work, and then the running project, as `underswell project stop`
// does. It returns at once: a job takes its time to end.
func (s *Service) Stop(ctx context.Context, name string) error {
	if _, err := s.images(ctx, name); err != nil {
		return err
	}
	j, err := s.job(ctx, name)
	if err != nil {
		return err
	}
	// The project that runs now: a later one of the same name is not this stop's.
	running, err := s.Docker.RunContainer(ctx, s.Docker.Output, name)
	if err != nil {
		return err
	}
	// Before the job ends: what waits is not started by itself after a Stop.
	s.mu.Lock()
	asking, cancel := context.WithTimeout(context.WithoutCancel(ctx), askLimit)
	defer cancel()
	held := openimage.Hold(asking, s.Docker.Output, openimage.JobName(s.Docker.Prefix, name))
	if f := s.follows[name]; f != nil && held == nil {
		f.cancel()
		delete(s.follows, name)
	}
	s.mu.Unlock()
	if held != nil {
		return held
	}
	go func() {
		if j.status == "running" {
			if _, err := s.Docker.Output(s.Run, "stop", "--time="+openimage.JobStopSeconds, j.id); err != nil {
				s.Log.Error("open project: stop the job", "project", name, "error", err.Error())
			}
		}
		one := s.one(name)
		one.Lock()
		defer one.Unlock()
		if err := openimage.EndSeen(s.Run, s.Docker.Output, running); err != nil {
			s.Log.Error("open project: stop", "project", name, "error", err.Error())
		}
	}()
	return nil
}
