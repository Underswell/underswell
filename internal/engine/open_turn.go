package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"underswell/internal/codexrun"
	"underswell/internal/models"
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
	Usage   func(json.RawMessage) // what the CLI reports for a turn
	Words   *string               // if set, it gets what the model said last in a turn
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
// opencode's text parts.
func lastWords(stream string) (words string) {
	for _, line := range strings.Split(stream, "\n") {
		var ev struct {
			Type, Result string
			Item         struct{ Type, Text string }
			Part         struct{ Text string }
		}
		if json.Unmarshal([]byte(line), &ev) != nil {
			continue
		}
		switch {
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

// Work is one turn.
func (o OpenAgent) Work(ctx context.Context, container, prompt string) error {
	e := o.Engine
	a := &attempt{id: turnID(o.Project), prod: product.Product{Open: true, RunTimeout: openTurnLimit},
		task: Task{Instruction: prompt}, sb: &sandbox.Sandbox{SockVolume: "uw-joined"}, joined: container}
	sel, err := e.openSelection(o.Entry)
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
		for _, o := range e.removalOrder(a) {
			args := []string{"rm", "--force", o.name}
			if o.kind == "network" {
				args = []string{"network", "rm", o.name}
			}
			e.docker(rctx, args...)
		}
	}()
	if o.Live != nil { // the job's engine takes one turn at a time
		plain := e.cfg.Streamer
		e.cfg.Streamer = liveStreamer{plain, o.Live}
		defer func() { e.cfg.Streamer = plain }()
	}
	for _, step := range []func(context.Context, *attempt) error{e.createNetwork, e.startProxy, e.waitSocket, e.startIdentity, e.follow} {
		if err = step(ctx, a); err != nil {
			break
		}
	}
	// A context of their own: a turn can be longer than the one made before it.
	after, done := detached(ctx)
	defer done()
	if o.Words != nil {
		out, _ := e.docker(after, "logs", IdentityName(a.id))
		*o.Words = lastWords(out.Stdout)
	}
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if a.verdict.Violation == nil && !a.killed {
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

// openCodeTurnFault judges an OpenCode turn's setup record and its container's exit as judge does for an attempt.
// Claude's and Codex's turns are judged by their stream alone.
func (e *Engine) openCodeTurnFault(ctx context.Context, a *attempt) error {
	if a.runtime().Name() != "opencode" {
		return nil
	}
	logs, err := e.cfg.Docker.Run(ctx, nil, "logs", IdentityName(a.id))
	if err != nil {
		return fmt.Errorf("setup: the identity's log was not read: %w", err)
	}
	rec := a.runtime().Setup(func() string { return logs.Stderr })
	if rec.Problem != "" {
		return fmt.Errorf("setup: %s", rec.Problem)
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
		return selection{}, fmt.Errorf("the model for \"Talking with your projects\" is on %s, which this server does not run; "+
			"in Models, assign one of its runtimes to it", entry.Runtime)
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
