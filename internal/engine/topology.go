package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"underswell/internal/product"
	"underswell/internal/sandbox"
)

func (e *Engine) docker(ctx context.Context, args ...string) (sandbox.Result, error) {
	res, err := e.cfg.Docker.Run(ctx, nil, args...)
	if err != nil {
		return res, fmt.Errorf("docker %s: %w: %s", args[0], err, strings.TrimSpace(res.Stderr))
	}
	return res, nil
}

// create runs a docker create command and records the object as this attempt's once it
// exists. A create that failed but left behind an object that carries this attempt's label
// is recorded too, so the teardown removes it; an object without the label is not ours and
// is never touched.
func (e *Engine) create(ctx context.Context, a *attempt, kind, name string, args ...string) (sandbox.Result, error) {
	res, err := e.docker(ctx, args...)
	if err == nil {
		a.own(kind, name)
		return res, nil
	}
	found, unanswered := e.carriesLabel(ctx, a, kind, name)
	if found {
		a.own(kind, name)
	}
	if unanswered != nil {
		err = fmt.Errorf("%w; %v", err, unanswered)
	}
	return res, err
}

// carriesLabel asks whether an object with this exact name and the attempt's label exists, up to
// sandbox.ExistenceTries times inside one detached two-minute context. When no try answered, the
// answer is "no" and the second result is the limit's text.
func (e *Engine) carriesLabel(ctx context.Context, a *attempt, kind, name string) (bool, error) {
	probe, cancel := detached(ctx)
	defer cancel()
	args := []string{"ps", "--all", "--format", "{{.Names}}", "--filter=name=" + name, "--filter=label=" + ownerLabel(a.id) + "=" + a.id}
	if kind == "network" {
		args = []string{"network", "ls", "--format", "{{.Name}}", "--filter=name=" + name, "--filter=label=" + ownerLabel(a.id) + "=" + a.id}
	}
	yes, err := sandbox.AskExistence(probe, e.cfg.ExistenceRetryWait, func(ctx context.Context) (bool, error) {
		res, err := e.cfg.Docker.Run(ctx, nil, args...)
		return err == nil && slicesContains(strings.Fields(res.Stdout), name), err
	})
	if err != nil {
		return false, sandbox.ExistenceUnanswered(kind, name, err)
	}
	return yes, nil
}

func slicesContains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func (e *Engine) createNetwork(ctx context.Context, a *attempt) error {
	_, err := e.create(ctx, a, "network", NetworkName(a.id), NetworkCreateArgs(a.id)...)
	return err
}

func (e *Engine) startProxy(ctx context.Context, a *attempt) error {
	args, err := ProxyRunArgs(ProxySpec{AttemptID: a.id, Image: a.sel.rt.ProxyImage, Network: NetworkName(a.id)})
	if err != nil {
		return err
	}
	if _, err := e.create(ctx, a, "container", ProxyName(a.id), args...); err != nil {
		return err
	}
	if _, err := e.docker(ctx, ProxyBridgeArgs(a.id)...); err != nil {
		return err
	}
	if err := e.waitListening(ctx, ProxyName(a.id)); err != nil {
		return err
	}
	if _, err := e.docker(ctx, ProxyProbeArgs(a.id)...); err != nil {
		return fmt.Errorf("egress preflight: %w", err)
	}
	return nil
}

// waitListening waits for the proxy's "listening on" line.
func (e *Engine) waitListening(ctx context.Context, container string) error {
	deadline := time.Now().Add(e.cfg.ReadyTimeout)
	for {
		logs, _ := e.cfg.Docker.Run(ctx, nil, "logs", container)
		if strings.Contains(logs.Stdout+logs.Stderr, "listening on") {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%s did not listen within %v; logs: %s", container, e.cfg.ReadyTimeout, strings.TrimSpace(logs.Stdout+logs.Stderr))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(e.cfg.PollEvery):
		}
	}
}

func (e *Engine) startSandbox(ctx context.Context, a *attempt) error {
	// The write paths come from the phase's own step of the composed product, set here by the engine
	// alone; never from the agent, the prompt or the task text. A task's stored product input may only
	// narrow them, derived here by the engine.
	writes, err := product.StepWrites(a.prod, a.task.ProductInput, a.step-1)
	if err != nil {
		return fmt.Errorf("write paths: %w", err)
	}
	req := a.dyn.into(sandbox.Request{AttemptID: a.id, ProjectDir: a.task.ProjectDir, ProjectVolume: a.task.ProjectVolume, TargetRef: a.task.TargetRef, BaseCommit: a.task.BaseCommit, Transfer: a.from, ToolTmp: a.prod.ToolTmp, Writes: writes,
		// Only the first step of a product that asks reads its starting tree.
		ReadStartTree: a.prod.ReadsStartTree(a.step - 1)})
	if a.prod.Open {
		if err := e.openRequest(ctx, a, &req); err != nil {
			return err
		}
	}
	sb, err := e.cfg.Sandboxes.Start(ctx, req)
	if err != nil {
		return err
	}
	a.sb = sb
	// the binding condition, before the agent starts: the starting tree is the snapshot the
	// predecessor's passing verdict judged. A mismatch never runs a model.
	if a.from != "" && (a.bind == "" || sb.StartDigest != a.bind) {
		return fmt.Errorf("binding: the starting tree's digest %s is not the snapshot digest %q of the passing verdict of predecessor %s", sb.StartDigest, a.bind, a.from)
	}
	// The product's start step, one approved command under the owner's bounds, runs here: after the
	// sandbox is up and its starting tree is bound, before the start tree, the brief and the identity
	// container, so before the agent's first tool and before the observer. A start that could not run,
	// timed out, exited non-zero or was truncated ends the attempt as errored, with a fixed reason
	// line and none of its output.
	if e.startStep != nil && !a.prod.Open {
		res, err := e.cfg.Sandboxes.ExecBounded(ctx, a.sb, e.startStep.Exec)
		if err := e.startStep.Failed(res, err); err != nil {
			return err
		}
	}
	e.recordPreparation(a)
	return nil
}

func (e *Engine) startIdentity(ctx context.Context, a *attempt) error {
	args, err := a.runtime().IdentityRunArgs(IdentitySpec{
		AttemptID: a.id, Image: a.sel.rt.IdentityImage, Network: NetworkName(a.id), SockVolume: a.sb.SockVolume,
		Model: a.sel.model, Effort: a.sel.effort, MaxTurns: e.cfg.MaxTurns, Prompt: product.PromptOf(a.preamble, a.task.Instruction), Slot: a.task.slot,
	}, e.cfg.Checker)
	if err != nil {
		return err
	}
	if a.joined != "" { // the socket is in the project container's own volume
		args = joinedArgs(args, a.sb.SockVolume, a.joined)
	}
	if a.turn { // a turn of a project can be cut and still read to its end
		args[len(args)-1] = turnScript(args[len(args)-1])
	}
	if _, err = e.create(ctx, a, "container", IdentityName(a.id), args...); err == nil && a.prod.Open {
		err = e.givePrompt(ctx, a) // here for a turn and for an attempt alike: its script waits for it
	}
	return err
}

// joinedArgs are args with the socket volume replaced by the volumes of the joined container.
func joinedArgs(args []string, volume, container string) []string {
	args = slices.Clone(args)
	if i := slices.Index(args, "--volume="+volume+":"+sandbox.SockDir); i >= 0 {
		args[i] = "--volumes-from=" + container
	}
	return args
}
