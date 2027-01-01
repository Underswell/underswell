package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"underswell/internal/codexrun"
	"underswell/internal/copilotrun"
	"underswell/internal/models"
	talk "underswell/internal/openwords"
	"underswell/internal/product"
	"underswell/internal/sandbox"
	"underswell/internal/storage"
)

// openTurnLimit bounds one turn of the model; the discovery's own limit ends it first.
const openTurnLimit = time.Hour

// OpenEngine is the engine of one open project's job: the model's turns alone, with no database port,
// lock or execution slot. Start and Run are never called on it.
func OpenEngine(c Config) *Engine {
	c.PollEvery = orDuration(c.PollEvery, 200*time.Millisecond)
	c.ExistenceRetryWait = orDuration(c.ExistenceRetryWait, sandbox.ExistenceRetryWait)
	c.ReadyTimeout = orDuration(c.ReadyTimeout, 30*time.Second)
	return &Engine{cfg: c, idle: make(chan struct{})}
}

// OpenAgent gives the model turns on the container of the open project: the identity container and its
// proxy are an attempt's, joined to the project's tool server through its socket volume, and removed
// after the turn. Entry is the model; no model is the unit's.
type OpenAgent struct {
	Engine  *Engine
	Project string
	Entry   models.Entry
	// SignedIn are the providers that somebody has signed in to; nil: not told.
	SignedIn []string
	Usage    func(json.RawMessage) // what the CLI reports for a turn
	Words    *string               // if set, it gets what the model said last in a turn
	// Lang is the language of the person's words, for the sentences the turn says itself.
	Lang talk.Lang
	// Live hears each message (says) and each command of the model while it works; nil: nobody.
	Live func(says bool, text string)
}

// LastWords is what the model said last in the latest turn, "" when that is not known.
func (o OpenAgent) LastWords() string {
	if o.Words == nil {
		return ""
	}
	return *o.Words
}

// lastWords reads the CLI's stream for the model's last message: codex's agent_message items, claude's result,
// opencode's text parts, Copilot's assistant.message with content.
func lastWords(stream string) (words string) {
	for _, line := range strings.Split(stream, "\n") {
		var ev struct {
			Type, Result string
			Item         struct{ Type, Text string }
			Part         struct{ Text string }
			Data         struct{ Content string }
		}
		if json.Unmarshal([]byte(line), &ev) != nil {
			continue
		}
		switch {
		case ev.Type == "assistant.message" && ev.Data.Content != "":
			words = ev.Data.Content
		case ev.Type == "text" && ev.Part.Text != "":
			words = ev.Part.Text
		case ev.Type == "item.completed" && ev.Item.Type == "agent_message":
			words = ev.Item.Text
		case ev.Type == "result" && ev.Result != "":
			words = ev.Result
		}
	}
	if len(words) > 1000 {
		words = strings.ToValidUTF8(words[len(words)-1000:], "")
	}
	return strings.TrimSpace(words)
}

// The containers and the network of a turn of a project's job are of no attempt: they carry labelTurn in the place of
// the attempt's label, so that no count or inventory of attempts takes them for one. The turn removes them by name.
const (
	turnPrefix = "open-" // of a turn's identity; an attempt's is a UUID
	labelTurn  = "uw.turn"
)

// ownerLabel is the label that the objects of id carry.
func ownerLabel(id string) string {
	if strings.HasPrefix(id, turnPrefix) {
		return labelTurn
	}
	return labelAttempt
}

// turnID is the identity of a project's turns.
func turnID(project string) string {
	sum := sha256.Sum256([]byte(project))
	return turnPrefix + hex.EncodeToString(sum[:6])
}

// TurnContainers are the containers of the agent of a project's turn.
func TurnContainers(project string) []string {
	return []string{IdentityName(turnID(project)), ProxyName(turnID(project))}
}

// Served says why no turn can be had with this entry, nil: one can.
func (o OpenAgent) Served() error {
	_, err := o.selection()
	return err
}

// selection is the turn's, refused when nobody has signed in to its provider: an installation with no sign-in
// still starts with a stand-in runtime.
func (o OpenAgent) selection() (selection, error) {
	sel, err := o.Engine.openSelection(o.Entry)
	if err == nil && o.SignedIn != nil && !slices.Contains(o.SignedIn, sel.runtime) {
		err = fmt.Errorf("%s has no sign-in on this installation: run underswell login %s", sel.runtime, sel.runtime)
	}
	return sel, err
}

// Work is one turn.
func (o OpenAgent) Work(ctx context.Context, container, prompt string) (err error) {
	e := o.Engine
	a := &attempt{id: turnID(o.Project), prod: product.Product{Open: true, RunTimeout: openTurnLimit},
		task: Task{Instruction: prompt}, openTurn: openTurn{turn: true, joined: container}, sb: &sandbox.Sandbox{SockVolume: "uw-joined"}}
	sel, err := o.selection()
	if err != nil {
		return err
	}
	a.sel = sel
	if o.Words != nil {
		*o.Words = "" // of this turn only
	}
	tctx, cancel := detached(ctx)
	defer cancel()
	for _, args := range [][]string{{"rm", "--force", IdentityName(a.id)}, {"rm", "--force", ProxyName(a.id)}, {"network", "rm", NetworkName(a.id)}} {
		e.docker(tctx, args...) // a job that was killed in a turn left them
	}
	defer func() {
		rctx, cancel := detached(ctx)
		defer cancel()
		var left []string
		for _, o := range e.removalOrder(a) {
			args, look := []string{"rm", "--force", o.name}, []string{"inspect", o.name}
			if o.kind == "network" {
				args, look = []string{"network", "rm", o.name}, []string{"network", "inspect", o.name}
			}
			if _, failed := e.docker(rctx, args...); failed == nil {
				continue
			}
			res, unseen := e.docker(rctx, look...)
			if unseen != nil {
				if said := res.Stderr + unseen.Error(); strings.Contains(said, "No such") || strings.Contains(said, "not found") {
					continue // it was never made
				}
			}
			left = append(left, o.name)
		}
		err = withLeft(err, left)
	}()
	// The job's engine takes one turn at a time.
	plain := e.cfg.Streamer
	defer func() { e.cfg.Streamer = plain }()
	if o.Live != nil {
		e.cfg.Streamer = liveStreamer{plain, o.Live}
	}
	var setup *SetupRecord
	e.cfg.Streamer = setupStreamer{e.cfg.Streamer, func() { setup = e.liveSetup(ctx, a) }}
	for _, step := range []func(context.Context, *attempt) error{e.createNetwork, e.startProxy, e.waitSocket, e.startIdentity} {
		if err = step(ctx, a); err != nil {
			break
		}
	}
	var cut handCut
	unsure := errors.As(err, &cut)
	started := err == nil || unsure // the CLI has, or may have, its prompt: from here the turn is judged
	switch {
	case err == nil:
		err = e.followTurn(ctx, a)
	case unsure:
		now, stop := context.WithCancel(ctx)
		stop() // the turn is stopped at once, and what it did is read
		_ = e.followTurn(now, a)
	}
	// A context of their own: a turn can be longer than the one made before it.
	after, done := detached(ctx)
	defer done()
	if o.Words != nil {
		out, _ := e.docker(after, "logs", IdentityName(a.id))
		*o.Words = lastWords(out.Stdout)
	}
	var end turnClose
	if started { // a broken rule wins over the time limit, a cancel and every other error
		v := a.verdict
		interrupted := err != nil || ctx.Err() != nil || a.timedOut || v.Violation != nil
		end = e.refusal(after, a, setup, interrupted)
	}
	switch {
	case end.refused != "":
		return RefusedTurn{end.refused}
	case end.unrun && unsure && ctx.Err() == nil:
		return fmt.Errorf("%w; the model did not start, there is nothing to set apart", err)
	case end.unrun:
		return errors.New("the turn was stopped while the model was still being set up: the model did not start, there is nothing to set apart")
	}
	err = o.ended(ctx, after, a, err)
	if started {
		o.sayWhoAnswered(ctx, after, a)
	}
	switch {
	case end.unread == nil:
	case err == nil:
		err = fmt.Errorf("the end of the turn could not be checked: %w", end.unread)
	default:
		err = fmt.Errorf("%w; the end of the turn could not be checked: %v", err, end.unread)
	}
	return err
}

// withLeft tells with the turn's end what of the turn could not be taken away.
func withLeft(err error, left []string) error {
	if len(left) == 0 {
		return err
	}
	said := "these could not be taken away and may still be there: " + strings.Join(left, ", ")
	var refused RefusedTurn
	switch {
	case errors.As(err, &refused):
		return RefusedTurn{refused.Why + "; " + said}
	case err == nil:
		return errors.New(said)
	}
	return fmt.Errorf("%w; %s", err, said)
}

// ended is what a turn that counts gives: nil, or why it ended badly.
func (o OpenAgent) ended(ctx, after context.Context, a *attempt, err error) error {
	e := o.Engine
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if a.verdict.Violation == nil && !a.killed {
		if why := e.copilotWhy(after, a); why != nil {
			if v := a.verdict.Result; o.Usage != nil && v != nil && v.Usage != nil {
				o.Usage(v.Usage)
			}
			return why
		}
		if err := e.openCodeTurnFault(after, a); err != nil {
			return err
		}
	}
	switch v := a.verdict; {
	case v.Violation != nil:
		return fmt.Errorf("watch: %s: %s", v.Violation.Reason, v.Violation.Detail)
	case v.Result == nil:
		return errors.New("the model's CLI ended without a result" + e.stderrTail(after, a))
	default:
		if o.Usage != nil && v.Result.Usage != nil {
			o.Usage(v.Result.Usage)
		}
		if v.Result.IsError {
			return errors.New("the model's CLI reported an error" + e.stderrTail(after, a))
		}
	}
	return nil
}

// copilotWhy is its judge's sentence for a Copilot turn that ended badly, else nil. It goes before the exit code,
// which is 1 for each of them.
func (e *Engine) copilotWhy(ctx context.Context, a *attempt) error {
	if v := a.verdict.Result; a.runtime().Name() == "copilot" && v != nil && v.IsError {
		logs, _ := e.cfg.Docker.Run(ctx, nil, "logs", IdentityName(a.id))
		if why, ok := copilotrun.StderrWhy(logs.Stderr); ok && why.Kind == "cut" { // no setup problem tells a network fault
			return errors.New(why.En)
		}
		return errors.New(v.Subtype)
	}
	return nil
}

// openCodeTurnFault judges an OpenCode or Copilot turn's container's exit as judge does for an attempt. Claude's and
// Codex's turns have no such judgement.
func (e *Engine) openCodeTurnFault(ctx context.Context, a *attempt) error {
	if n := a.runtime().Name(); n != "opencode" && n != "copilot" {
		return nil
	}
	state, err := e.docker(ctx, "inspect", "--format", "{{.State.Running}}", IdentityName(a.id))
	if err != nil {
		return fmt.Errorf("identity state: %w", err)
	}
	if strings.TrimSpace(state.Stdout) != "false" {
		return errors.New("the identity's container is not seen stopped: its exit code does not count")
	}
	if err := e.readExit(ctx, a); err != nil {
		return fmt.Errorf("identity exit code: %w", err)
	}
	if a.exit != 0 {
		return fmt.Errorf("the CLI exited with exit code %d%s", a.exit, e.stderrTail(ctx, a))
	}
	return nil
}

// storageKeySounder is the assignment key whose model opens a project.
var storageKeySounder = storage.AssignmentKey{Product: "sounder", Role: "sounder"}

// openSelection is the selection of an open turn: the entry's, or the unit's when there is none.
func (e *Engine) openSelection(entry models.Entry) (selection, error) {
	if entry.Model == "" {
		s := e.legacySelection(storageKeySounder)
		s.rt = e.primary()
		return s, nil
	}
	rt, ok := runtimeOf(runtimesOf(e.cfg), entry.Runtime)
	if !ok {
		return selection{}, fmt.Errorf("the model for \"Talking with your projects\" is on %s, which has no sign-in that this "+
			"server can use: run underswell login %s, or in Models assign one of its other runtimes to it", entry.Runtime, entry.Runtime)
	}
	effort := entry.Effort
	if entry.Runtime == "codex" && effort == "" {
		effort = codexrun.DefaultEffort(entry.Model)
	}
	return selection{key: storageKeySounder, runtime: entry.Runtime, model: entry.Model, effort: effort, rt: rt}, nil
}

// waitSocket waits for the tool server of the joined container.
func (e *Engine) waitSocket(ctx context.Context, a *attempt) error {
	deadline := time.Now().Add(e.cfg.ReadyTimeout)
	for {
		_, err := e.docker(ctx, "exec", a.joined, "test", "-S", sandbox.SockPath)
		if err == nil || time.Now().After(deadline) || ctx.Err() != nil {
			return err
		}
		time.Sleep(e.cfg.PollEvery)
	}
}
