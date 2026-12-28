// Package product is the core's side of a product: the value a product registers, and the checks the core makes when it
// is composed. The core runs a product's tools and applies its gates; it never knows what they mean. Products are Go
// packages compiled into the binary; only it hands one to the engine.
package product

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"underswell/internal/sandbox"
	"underswell/internal/textenv"
)

// Product is what a product registers: its roles, the fixed-argv tools the engine runs on an
// attempt's final commit, the evidence kinds their results are recorded as, and the gates that
// judge that evidence, and the workflow, the ordered steps its roles take. Key is the model
// assignment key, separate from Name.
type Product struct {
	Name, Key string
	Roles     []Role
	Tools     []Tool
	Kinds     []Kind
	Gates     []Gate
	Dynamic   *Product // the product an attempt with prepared dependencies runs instead (ForDynamic); nil: this one
	Gradle    *Product // the product an attempt whose resolved build tool is gradle runs instead (ForBuildTool); nil: this one
	// SetGates judge a step across the task's settled steps.
	SetGates []SetGate
	Workflow []Step
	// Input is set by a product that takes an input with the task; nil refuses one.
	Input *TaskInput
	// Pin is set by a product whose phases record the identity of their observer; nil records none.
	Pin *Pin
	// StartTree is set by a product whose first step asks for its starting tree; nil records none.
	StartTree *StartTree
	// FinalTree is set by a product whose phases record their candidate's manifest, from the candidate snapshot's stream;
	// nil records none.
	FinalTree *StartTree
	// Observation is set by a product whose phases record what was observed; nil records none.
	Observation *Observation
	// Brief is set by a product whose phases record what they are given; nil records none.
	Brief                                      *Brief
	ImageProfile, KeepHead, ToolTmp, Ecosystem string // ImageProfile names its approved profile image, empty the production one; KeepHead: checkKeepHead; ToolTmp: checkToolTmp; Ecosystem: the toolchain ecosystem of a product with no profile (go; node for the angular products), read by EcosystemOf
	// StartStep is set by a product whose containers need one approved command run as soon as they are up.
	StartStep     *StartStep    // nil runs none and changes nothing for the product
	RunTimeout    time.Duration // caps one run of the product's agent; zero is the engine's default
	VerifyTimeout time.Duration // caps one verification of the product's attempt; zero is the engine's
	Remote        *Remote       // set by a product that builds remote UW Vessel jobs; nil builds none
	DepsLock      *DepsLock     // set by a product whose task input may ask for a dependency change; nil takes none
	Open          bool          // the attempt works in the project's own image, with network and the run tool
}

// Role is a role the product defines; each one takes exactly one step of the workflow.
type Role struct{ Name string }

// Step is one phase of the workflow, a fixed value: the role whose agent runs it, the names of the
// tools the engine runs on its final commit, the names of the gates that judge their evidence, and
// the inputs it takes. There are no loops, retries, conditions or agent-chosen commands: the
// workflow is compiled, ordered data.
type Step struct {
	Role  string
	Tools []string
	Gates []string
	// SetGates are the names of the product's set gates that judge the step across the task's settled
	// steps; a step judged by them alone needs no gate.
	SetGates []string
	Inputs   []string
	// Writes is where the step's agent may write: "*" alone for the whole worktree, or
	// worktree-relative exact files and directory prefixes ending in "/". The engine alone gives it to
	// the tool server; a step without it is refused at composition.
	Writes []string
	// StartTree asks the engine to read the step's starting tree once, before its agent, and record it
	// through the product's StartTree. Only the first step may ask.
	StartTree bool
}

// The inputs a step can take: the task's instruction, which every step takes, and the
// accepted candidate of the step before it, which every step but the first takes.
const (
	InputInstruction = "instruction"
	InputPredecessor = "predecessor"
)

// Steps is a copy of p's workflow; changing it changes nothing of p.
func (p Product) Steps() []Step {
	out := make([]Step, len(p.Workflow))
	for i, s := range p.Workflow {
		out[i] = Step{Role: s.Role, Tools: slices.Clone(s.Tools), Gates: slices.Clone(s.Gates), SetGates: slices.Clone(s.SetGates), Inputs: slices.Clone(s.Inputs), Writes: slices.Clone(s.Writes), StartTree: s.StartTree}
	}
	return out
}

// Tool is a command the engine runs in the attempt's sandbox, on the final commit, after the
// agent's CLI has ended. Nothing of the agent reaches it: its argv is fixed and must be a command
// the owner approved by name, and its environment is the core's (Env), never the product's.
type Tool struct {
	Name      string   // the owner's name of the command in the approved list
	Argv      []string // equal, byte for byte, to the approved argv of Name
	Timeout   time.Duration
	OutputCap int // bytes kept of each of stdout and stderr

	Kind, Subject string      // the ledger kind and subject its result is recorded as
	Exec          *RemoteExec // set on a tool that runs on another machine, described by Exec alone; nil is a sandbox tool
	// Result turns the bounded run on commit into the payload of its ledger entry. It does no
	// I/O. An error means the run cannot be recorded, and the attempt is errored.
	Result func(commit string, r sandbox.ExecResult) (Output, error)
	EnvFor func(input, recorded json.RawMessage) []string // the open judge's alone (open.go)
}

// Output is what a tool's run gives: the payload of its ledger entry, and Detail, text of the
// run in a form the product's own gates read (the kept standard error, for instance), which a
// gate may quote in a reason. Detail is never stored.
type Output struct {
	Payload json.RawMessage
	Detail  string
}

// Spec is the bounded exec the engine runs for t: its argv, the core's environment, timeout and cap.
func (t Tool) Spec() sandbox.ExecSpec {
	return sandbox.ExecSpec{Argv: slices.Clone(t.Argv), Env: Env(), Timeout: t.Timeout, Cap: t.OutputCap}
}

// Kind is an evidence kind of the product: its name, unique across the core and every
// product, and the strict decoding of its payload into its Go type (unknown fields refused).
type Kind struct {
	Name   string
	Decode func(payload json.RawMessage) error
	// Agree says whether the recorded payload of a tool's run on commit and the verifier's re-run of
	// the same tool on the candidate snapshot agree. It is a pure function; a kind that a tool records
	// must have one, because the verifier re-runs every tool.
	Agree func(commit string, recorded, rerun json.RawMessage) Agreement
}

type Agreement struct {
	Agree  bool
	Reason string
}

// Gate is a fixed policy of the product: a pure function over one piece of evidence of its
// kind. It does no I/O and has no port.
type Gate struct {
	Name  string
	Kind  string
	Judge func(Evidence) Judgment
}

// Evidence is what a gate judges: the kind and payload of a ledger entry, and the Detail of
// the run that produced it when the engine judges it live (empty otherwise).
type Evidence struct {
	Kind    string
	Payload json.RawMessage
	Detail  string
}

// Judgment is a gate's answer; Reason says why it did not pass.
type Judgment struct {
	Passed bool
	Reason string
}

// env is the whole environment of a product tool's process (measured in the finding of 2026-11-09);
// the sandbox runs it under `env -i`, so nothing else of the container, its image or the engine is
// seen. It is the project language's environment (the sandbox image's Go toolchain), the same for
// every tool.
var env = append([]string{
	"GOTOOLCHAIN=local",                    // never download a toolchain
	"GOFLAGS=",                             // no flag from the environment changes the command
	"GOWORK=off",                           // no go.work file picks other code
	"GOPROXY=off",                          // never fetch a module
	"GOENV=off",                            // no go env file changes the settings
	"CGO_ENABLED=0",                        // as the sandbox image's own environment
	"HOME=/tmp",                            // the only writable place of the read-only root
	"GOCACHE=/tmp/gocache",                 // build cache
	"GOPATH=/tmp/gopath",                   // module cache
	"PATH=/usr/local/go/bin:/usr/bin:/bin", // the toolchain and env, nothing from /go/bin
}, textenv.Vars()...) // UTF-8 file names and text

// Env is a copy of the fixed environment of every product tool.
func Env() []string { return slices.Clone(env) }

// Check is the composition check of p: every name is set and unique, every tool is a command
// the owner approved with exactly its argv, every tool and gate names a kind of p, and no
// kind of p takes a name in reserved (the core's own kinds), and the workflow is a fixed,
// ordered run of p's roles (checkWorkflow).
func Check(p Product, reserved []string) error {
	var problems []error
	bad := func(format string, args ...any) { problems = append(problems, fmt.Errorf(format, args...)) }
	if p.Name == "" {
		bad("the product has no name")
	}
	unique := func(what string, names []string) {
		seen := map[string]bool{}
		for _, n := range names {
			if n == "" {
				bad("a %s has no name", what)
			} else if seen[n] {
				bad("two %ss are named %q", what, n)
			}
			seen[n] = true
		}
	}
	names := func(n int, at func(int) string) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = at(i)
		}
		return out
	}
	unique("role", names(len(p.Roles), func(i int) string { return p.Roles[i].Name }))
	unique("tool", names(len(p.Tools), func(i int) string { return p.Tools[i].Name }))
	unique("kind", names(len(p.Kinds), func(i int) string { return p.Kinds[i].Name }))
	unique("gate", append(names(len(p.Gates), func(i int) string { return p.Gates[i].Name }),
		names(len(p.SetGates), func(i int) string { return p.SetGates[i].Name })...))

	kinds := map[string]bool{}
	agrees := map[string]bool{}
	for _, k := range p.Kinds {
		kinds[k.Name] = true
		agrees[k.Name] = k.Agree != nil
		if slices.Contains(reserved, k.Name) {
			bad("kind %q is a kind of the core", k.Name)
		}
		if k.Decode == nil {
			bad("kind %q has no decoder", k.Name)
		}
	}
	checkRemoteTools(p, kinds, agrees, bad)
	for _, t := range p.Tools {
		if t.Exec != nil {
			continue // checked by checkRemoteTools
		}
		approvedArgv, ok := approvedArgv(t.Name)
		switch {
		case !ok:
			bad("tool %q is not a command the owner approved by name", t.Name)
		case !slices.Equal(t.Argv, approvedArgv):
			bad("tool %q runs %q, not the approved argv %q", t.Name, t.Argv, approvedArgv)
		}
		if t.Timeout <= 0 || t.OutputCap <= 0 {
			bad("tool %q needs a timeout and an output cap", t.Name)
		}
		if !kinds[t.Kind] {
			bad("tool %q records kind %q, which the product does not register", t.Name, t.Kind)
		} else if !agrees[t.Kind] {
			bad("kind %q of tool %q has no agreement function", t.Kind, t.Name)
		}
		if t.Subject == "" {
			bad("tool %q has no subject", t.Name)
		}
		if t.Result == nil {
			bad("tool %q has no result function", t.Name)
		}
	}
	for _, g := range p.Gates {
		if !kinds[g.Kind] {
			bad("gate %q judges kind %q, which the product does not register", g.Name, g.Kind)
		}
		if g.Judge == nil {
			bad("gate %q has no judge", g.Name)
		}
	}
	checkWorkflow(p, bad)
	checkKeepHead(p, bad)
	checkToolTmp(p, bad)
	checkInput(p.Input, bad)
	checkPin(p, bad)
	checkStartTree(p, reserved, bad)
	checkFinalTree(p, reserved, bad)
	checkObservation(p, reserved, bad)
	checkSetGates(p, bad)
	checkBrief(p, reserved, bad)
	if _, _, err := p.StartSpec(); err != nil {
		bad("%v", err)
	}
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("product %q: %w", p.Name, err)
	}
	return nil
}
