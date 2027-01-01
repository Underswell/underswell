// Package opendiscover gets an open project running: an agent reads without network and lists the live servers,
// then makes the project run with those cut off; Underswell repeats it, and only that repeat says "running".
// Nothing here refuses a project: an error is only what Underswell itself could not do.
package opendiscover

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"underswell/internal/openimage"
)

// Network is the network of one of the project's containers: none at all, or all but the servers in Cut.
type Network struct {
	None bool
	Cut  []string
}

// Box is the project's side: its containers and images.
type Box interface {
	// Start gives the ID of the container that it made.
	Start(ctx context.Context, image, container string, n Network) (string, error)
	Freeze(ctx context.Context, container string, cut []string, asks string) (image string, err error)
	// Kill removes the container; Stop ends it and keeps it, for work that no image holds.
	Kill(ctx context.Context, container string)
	Stop(ctx context.Context, container string) error
	// SetApart stops the container of a refused turn and renames it; it removes nothing.
	SetApart(ctx context.Context, id string) (openimage.Apart, error)
	// List reads the servers to cut off that the image's /uw/project.json lists.
	List(ctx context.Context, image string) openimage.Listed
	// Talk adds more to the conversation that the container has and returns its end; Ask takes the question that
	// the agent left for the user, "" when it left none.
	Talk(ctx context.Context, container, more string) (string, error)
	Ask(ctx context.Context, container string) (string, error)
	// Rerun is Underswell's own run of the written commands in a new container of the image; its Image is the one
	// that has the run recorded. A project that does not come up is not OK, with the failed commands' output in
	// Report; err is Underswell's own failure.
	Rerun(ctx context.Context, image string, n Network) (Repeated, error)
}

// Agent works on the running container until it ends its turn.
type Agent interface {
	Work(ctx context.Context, container, prompt string) error
}

// Config is one discovery.
type Config struct {
	Box          Box
	Agent        Agent
	Container    string        // the name of the attempt's container
	Total        time.Duration // the whole attempt; zero is DefaultTotal
	RealServices bool          // the user keeps the project's live servers reachable
	Words        string        // what the user says to the agent
	Machine      string        // said besides the instruction, for a project of --on: OnMachine

	Say func(step, image string) // every step as it begins, with the last image; nil: not told
}

// DefaultTotal and Repeats bound one job: after that many failed repeats the user is told and may speak.
const (
	DefaultTotal = 60 * time.Minute
	Repeats      = 3
)

// Result is what the user is told.
type Result struct {
	Image    string   // the last frozen image
	Passed   bool     // Underswell's own repeat passed
	Asked    string   // the agent's question, which ends the job before a repeat
	Report   string   // what the last repeat said
	Outside  []string // the servers the project's settings name
	Cut      bool     // whether they were cut off
	Problems []string // the agent's passes that did not end well

	unsaid   string // what the next turn's container still has to get into the conversation
	Older    bool   // the repeat's start was answered by something older
	Unproved string // "" or the repeat's line on test_one
}

// Discover runs one job on the project's image: an image with no commands file is first read with no network;
// then the agent gets the project running with the listed servers cut off and Underswell repeats it, turn after
// turn, until the repeat passes, the agent asks the user something, the third repeat in a row fails or the time is
// over.
func Discover(ctx context.Context, c Config, image string) (Result, error) {
	if c.Total == 0 {
		c.Total = DefaultTotal
	}
	work, cancel := context.WithTimeout(ctx, c.Total)
	defer cancel()
	r := Result{Image: image, Cut: !c.RealServices}
	if c.Words != "" {
		r.unsaid = c.Words + "\n" // entries of the conversation already (openimage.Join)
	}
	if c.Say == nil {
		c.Say = func(string, string) {}
	}

	l, err := c.list(ctx, &r)
	if err != nil {
		return r, err
	}
	if r.Cut && l.Failed { // names that docker did not read are lost by whatever is written instead
		return r, fmt.Errorf("%s, so which live servers to cut off from the project is not known; nothing was run; open the project again", l.Why)
	}
	if !l.File && l.Why == "" {
		c.Say("reading the project, without network", r.Image)
		if err := c.pass(ctx, work, &r, Network{None: true}, readPrompt); err != nil {
			return r, err
		}
		if l, err = c.list(ctx, &r); err != nil {
			return r, err
		}
		if !l.File && l.Why == "" {
			if r.Asked != "" {
				return r, nil
			}
			return r, fmt.Errorf("the agent could not work in the project's container; its last words: %s", c.lastWords(r))
		}
	}
	c.Say("getting it running", r.Image)
	for failed := 1; ; failed++ {
		if err := c.readable(ctx, work, &r, l); err != nil || r.Asked != "" {
			return r, err
		}
		if err := c.pass(ctx, work, &r, c.network(r), ""); err != nil || r.Asked != "" {
			return r, err
		}
		if l, err = c.list(ctx, &r); err != nil {
			return r, err
		}
		if err := c.readable(ctx, work, &r, l); err != nil || r.Asked != "" {
			return r, err
		}
		c.Say("Underswell repeats the project's commands in a new container", r.Image)
		// The repeat is bounded by its own limits, not by the agent's time: a result must be Underswell's.
		got, err := c.Box.Rerun(ctx, r.Image, c.network(r))
		if err != nil {
			return r, fmt.Errorf("repeating the project: %w", err)
		}
		if got.Image == r.Image { // no image has the repeat's words yet
			r.unsaid = openimage.TalkEntry(openimage.UnderswellsRepeat, got.Report)
		}
		r.Passed, r.Report, r.Image = got.OK, got.Report, got.Image
		r.Older, r.Unproved = got.Older, got.Unproved
		ok, why := got.OK, "the repeat failed"
		if told := got.notes(); ok && len(told) > 0 {
			why, ok = strings.Join(told, "; "), false
		}
		if ok || failed == Repeats || work.Err() != nil {
			return r, nil
		}
		c.Say(why+"; the agent goes on", r.Image)
		if l, err = c.list(ctx, &r); err != nil {
			return r, err
		}
	}
}

// notes are what a repeat that is ok still has to tell the agent.
func (r Repeated) notes() (told []string) {
	if r.NewFiles != "" {
		told = append(told, openimage.NewFilesNote)
	}
	for _, note := range []string{openimage.OneTestNote, openimage.CheckLostNote, openimage.PipeNote} {
		if strings.HasPrefix(r.Unproved, note) {
			told = append(told, note)
		}
	}
	return told
}

// words is what the agent said last, "" when it cannot tell.
func (c Config) words() string {
	if a, ok := c.Agent.(interface{ LastWords() string }); ok {
		return a.LastWords()
	}
	return ""
}

// lastWords is what the agent said last, or else how its turn ended.
func (c Config) lastWords(r Result) string {
	if w := c.words(); w != "" {
		return w
	}
	if len(r.Problems) > 0 {
		return r.Problems[len(r.Problems)-1]
	}
	return "it said nothing"
}

func (c Config) network(r Result) Network {
	if !r.Cut {
		return Network{}
	}
	return Network{Cut: r.Outside}
}

// Unsaved is a turn whose work no image holds: the container that holds it is kept, stopped.
type Unsaved struct {
	Container string
	Err       error
	Running   error // why the container could not be stopped, nil: it is stopped
}

func (u Unsaved) Error() string {
	state := "stopped"
	if u.Running != nil {
		state = "but " + u.Running.Error()
	}
	return fmt.Sprintf("%v; the container %s holds this turn's work and is kept, %s: free what the error names, then open the project again: the next job keeps that work first", u.Err, u.Container, state)
}

func (u Unsaved) Unwrap() error { return u.Err }

// pass gives the agent one turn in a new container of the last image, with the conversation so far, and freezes
// what it left, also when the turn did not end well or the time is over.
func (c Config) pass(ctx, work context.Context, r *Result, n Network, prompt string) error {
	after := context.WithoutCancel(ctx)
	box, err := c.Box.Start(ctx, r.Image, c.Container, n)
	if err != nil {
		return fmt.Errorf("starting the project's container: %w", err)
	}
	unsaved := false
	defer func() {
		if !unsaved {
			c.Box.Kill(after, c.Container)
		}
	}()
	// keep leaves the container that alone holds the turn's work, stopped.
	keep := func(err error) error {
		unsaved = true
		return Unsaved{c.Container, err, c.Box.Stop(after, c.Container)}
	}
	talk, err := c.Box.Talk(after, c.Container, r.unsaid)
	if err != nil {
		return fmt.Errorf("keeping what was said: %w", err)
	}
	r.unsaid = ""
	// The line of the form is the file's, not part of what was said: it is gone before the prompt is measured.
	if _, rest, ok := strings.Cut("\n"+talk, "\n"+openimage.FormMark+"\n"); ok {
		talk = talk[:len(talk)-len(rest)-min(len(talk)-len(rest), len(openimage.FormMark)+1)] + rest
	}
	prompt = instruction + c.Machine + prompt
	if talk != "" {
		prompt += said(talk, c.Words, promptMax-len(prompt))
	}
	worked := c.Agent.Work(work, c.Container, prompt)
	var no interface {
		error
		Refused()
	}
	if errors.As(worked, &no) { // no image of this container, and it is not removed
		unsaved = true
		own, cancel := context.WithTimeout(after, time.Minute)
		defer cancel()
		apart, err := c.Box.SetApart(own, box)
		return Refusal{Why: no, Container: c.Container, Apart: apart, Failed: err}
	}
	if err := worked; err != nil {
		r.Problems = append(r.Problems, err.Error())
	}
	more := ""
	if w := c.words(); w != "" {
		c.Say("the agent: "+w, r.Image)
		more = openimage.TalkEntry(openimage.TheAgent, w)
	}
	if _, err := c.Box.Talk(after, c.Container, more); err != nil {
		return keep(fmt.Errorf("keeping what was said: %w", err))
	}
	asked, askErr := c.Box.Ask(after, c.Container) // the turn's work is kept also when this fails
	r.Asked = asked
	// The label is from the question in hand: no text of the project forges or hides it. A turn that failed and
	// left none may not have heard what was said: it is not known whether the agent still asks.
	asks := openimage.AsksNo
	switch {
	case askErr != nil:
		asks = ""
	case asked != "":
		asks = openimage.AsksYes
	case worked != nil:
		asks = ""
	}
	image, err := c.Box.Freeze(after, c.Container, c.network(*r).Cut, asks)
	if err != nil {
		return keep(fmt.Errorf("keeping the project's container: %w", err))
	}
	r.Image = image
	if askErr != nil {
		return fmt.Errorf("reading the agent's question: %w", askErr)
	}
	return nil
}

// promptMax is the largest prompt that a turn takes (engine.IdentitySpec).
const promptMax = 16 * 1024

// said is what of the conversation goes with a prompt that has room bytes left: the newest whole lines that fit,
// and always the whole of what the user says now. The whole conversation stays in the container's file.
func said(talk, words string, room int) string {
	head := "Said so far, the newest last:\n"
	if len(head)+len(talk) <= room {
		return head + talk
	}
	head = "Said so far, the newest last (only the newest lines; all of it is in /uw/talk.md):\n"
	kept := newestLines(talk, room-len(head))
	// What the user says now is his entries: a notice of Underswell among them stays in the conversation only.
	var his []string
	for _, line := range strings.Split(words, "\n") {
		if !strings.HasPrefix(line, openimage.UnderswellsNotice+":") {
			his = append(his, line)
		}
	}
	now := strings.Join(his, "\n") + "\n"
	if now == "\n" || strings.Contains("\n"+kept, "\n"+words+"\n") || strings.Contains("\n"+kept, "\n"+now) {
		return head + kept
	}
	now = "What the user says now:\n" + now
	if len(head)+len(now) > room {
		return head + "What the user says now is too long to stand here: read it in that file.\n"
	}
	return head + newestLines(talk, room-len(head)-len(now)) + now
}

// newestLines is the end of talk in room bytes at most, from a line's beginning.
func newestLines(talk string, room int) string {
	if len(talk) <= room {
		return talk
	}
	if room <= 0 {
		return ""
	}
	cut := len(talk) - room
	if talk[cut-1] != '\n' {
		_, end, _ := strings.Cut(talk[cut:], "\n")
		return end
	}
	return talk[cut:]
}

// list reads the image's list; its names are added to the result's, which never get fewer.
func (c Config) list(ctx context.Context, r *Result) (openimage.Listed, error) {
	ctx, cancel := context.WithTimeout(ctx, c.Total)
	defer cancel()
	l := c.Box.List(ctx, r.Image)
	for _, name := range l.Names {
		if !slices.Contains(r.Outside, name) {
			r.Outside = append(r.Outside, name)
		}
	}
	return l, l.Broken
}

// readable is the rule before every turn with network: an unreadable list is asked for once more, without one,
// and a question of that turn ends the job. r.Asked comes in set only by the first reading turn.
func (c Config) readable(ctx, work context.Context, r *Result, l openimage.Listed) error {
	asked := r.Asked
	r.Asked = "" // what a turn without network could not get, the next one gets by itself (Vapor, 2026-12-24)
	if !r.Cut || l.Why == "" {
		return nil
	}
	c.Say(l.Why+"; the agent is asked again, without network", r.Image)
	if err := c.pass(ctx, work, r, Network{None: true}, readPrompt+l.Why+"\n"); err != nil {
		for _, q := range []string{asked, r.Asked} { // the job's output is this error: the questions stay in it
			if q != "" {
				err = fmt.Errorf("%w; the agent asks: %s", err, q)
			}
		}
		return err
	}
	if r.Asked != "" {
		return nil
	}
	l, err := c.list(ctx, r)
	if err != nil {
		return err
	}
	if l.File && l.Why == "" {
		return nil
	} else if l.Why == "" {
		l.Why = "project.json is not there"
	}
	b := &strings.Builder{}
	fmt.Fprintf(b, "nothing more is run with network, because the list of live servers to cut off could not be read (%s); open the project again and tell the agent what to write instead", l.Why)
	if asked != "" {
		fmt.Fprint(b, "; the agent asks: ", asked)
	}
	for _, p := range r.Problems {
		fmt.Fprint(b, "; an agent's turn did not end well: ", p)
	}
	return errors.New(b.String())
}

// Text is what Underswell says of the job; the screen of the running project says the rest.
func (r Result) Text() string {
	b := &strings.Builder{}
	for _, p := range r.Problems {
		fmt.Fprintln(b, "an agent's turn did not end well:", p)
	}
	switch {
	case r.Asked != "":
		fmt.Fprintln(b, "The agent asks:", r.Asked)
	case r.Passed && r.Older:
		fmt.Fprintln(b, "not proved running: no command of Underswell's repeat failed, but "+openimage.OlderNote)
	case r.Passed:
		fmt.Fprintln(b, "running: Underswell repeated the project's commands in a new container and they worked")
	default:
		fmt.Fprintln(b, "not all of it runs: Underswell's own repeat ended with what follows")
		fmt.Fprintln(b, strings.TrimRight(r.Report, "\n"))
	}
	if r.Passed && r.Asked == "" && r.Unproved != "" {
		fmt.Fprintln(b, r.Unproved)
	}
	return b.String()
}
