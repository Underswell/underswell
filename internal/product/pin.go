package product

import (
	"encoding/json"
	"slices"
	"time"
)

// Pin is set by a product whose phases are observed by a pinned tool. Before a step that runs Tool
// starts its agent, the engine builds the pin from measured facts alone (PinFacts) and records it
// as one entry of Kind and Subject. No agent, prompt, task text or product input reaches it.
type Pin struct {
	Tool          string // the name of the pinned tool
	Kind, Subject string // the ledger kind (the product's own) and subject of the pin
	// Encode turns the facts into the pin's payload. It is pure: no I/O, no clock.
	Encode func(PinFacts) (json.RawMessage, error)
	// Remote turns the approved environment row the engine selected, and the remote tool, into the identity the pin
	// records in place of an image: the row's name, its identity digest, its environment digest and the digest of the
	// tool's command. It is pure. A pin of a remote tool has none without it.
	Remote func(row EnvironmentRow, t Tool) (RemoteFacts, error)
}

// PinFacts is what the engine measures for a pin: the pinned tool's fixed spec (its owner-approved
// name and argv, the core's environment, its timeout and its cap of each stream), the image
// identity of the attempt's sandbox container, and the running engine binary's digest.
type PinFacts struct {
	Tool      string
	Argv, Env []string
	Timeout   time.Duration
	OutputCap int
	Image     string // `docker inspect --format {{.Image}}` of the sandbox container
	Binary    string // the engine binary's SHA-256, read once at start
	// Remote is the identity of a tool that runs on another machine, in place of Image.
	Remote *RemoteFacts
}

// PinFacts are t's facts under the given image and binary identities, as copies.
func (t Tool) PinFacts(image, binary string) PinFacts {
	spec := t.Spec()
	return PinFacts{Tool: t.Name, Argv: spec.Argv, Env: spec.Env, Timeout: spec.Timeout, OutputCap: spec.Cap, Image: image, Binary: binary}
}

// PinnedTool is the tool whose pin step (from 0) records: p's pinned tool when that step runs it.
// A product without a pin, a step that does not run the tool or a step that does not exist has
// none.
func (p Product) PinnedTool(step int) (Tool, bool) {
	if p.Pin == nil || step < 0 || step >= len(p.Workflow) || !slices.Contains(p.Workflow[step].Tools, p.Pin.Tool) {
		return Tool{}, false
	}
	for _, t := range p.Tools {
		if t.Name == p.Pin.Tool {
			return t, true
		}
	}
	return Tool{}, false
}

// checkPin reports, through bad, a pin that names no tool or kind of p, or lacks its subject or
// its encoder.
func checkPin(p Product, bad func(format string, args ...any)) {
	pin := p.Pin
	if pin == nil {
		return
	}
	if !slices.ContainsFunc(p.Tools, func(t Tool) bool { return t.Name == pin.Tool }) {
		bad("the pin pins tool %q, which the product does not register", pin.Tool)
	}
	if !slices.ContainsFunc(p.Kinds, func(k Kind) bool { return k.Name == pin.Kind }) {
		bad("the pin records kind %q, which the product does not register", pin.Kind)
	}
	if pin.Subject == "" {
		bad("the pin has no subject")
	}
	if pin.Encode == nil {
		bad("the pin has no Encode")
	}
}
