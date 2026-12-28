package engine

import (
	"context"
	"errors"
	"fmt"

	"underswell/internal/evidence"
	"underswell/internal/product"
)

// buildPin builds the phase's observer pin once its sandbox runs and before its agent starts: the
// product's encoder gets only measured facts, the pinned tool's fixed spec, the image identity of
// the sandbox container and the binary digest read at start. No agent, prompt, task text or product
// input reaches it. The payload is decoded by the pin kind's strict decoder and appended to the
// attempt's ledger here, before the agent, so no entry of the attempt comes before it. A step that
// does not run the pinned tool has no pin; a pin that cannot be built or appended errors the
// attempt here, so no agent starts.
func (e *Engine) buildPin(ctx context.Context, a *attempt) error {
	tool, ok := a.prod.PinnedTool(a.step - 1)
	if !ok {
		return nil
	}
	if a.sb.ImageID == "" {
		return errors.New("the sandbox container's image identity was not measured")
	}
	pin := a.prod.Pin
	facts := tool.PinFacts(a.sb.ImageID, e.binary)
	if tool.Exec != nil {
		var err error
		if facts, err = remotePinFacts(pin, tool, e.binary); err != nil {
			return err
		}
	}
	if err := facts.Check(); err != nil {
		return err
	}
	raw, err := pin.Encode(facts)
	if err != nil {
		return err
	}
	if err := a.decode(pin.Kind, raw); err != nil {
		return err
	}
	entry, err := evidence.NewEntry(pin.Kind, pin.Subject, raw)
	if err != nil {
		return err
	}
	return e.appendRecord(ctx, a, entry)
}

// approvedEnvironments reads the compiled copy of the owner's approved remote environments; a variable so that a check can give others.
var approvedEnvironments = product.ApprovedEnvironments

// currentEnvironment is the one approved environment row whose status is current. Read afresh for each pin, so a row
// retired or replaced is never carried over. None current, two current, a name used twice or a copy that cannot be read
// is an error: the attempt errors before its agent.
func currentEnvironment() (product.EnvironmentRow, error) {
	rows, err := approvedEnvironments()
	if err != nil {
		return product.EnvironmentRow{}, fmt.Errorf("the approved macOS environments cannot be read: %w", err)
	}
	var current []product.EnvironmentRow
	names := map[string]bool{}
	for _, r := range rows {
		if names[r.Name] {
			return product.EnvironmentRow{}, fmt.Errorf("the approved macOS environments name %q twice", r.Name)
		}
		names[r.Name] = true
		if r.Status == product.EnvironmentCurrent {
			current = append(current, r)
		}
	}
	switch len(current) {
	case 0:
		return product.EnvironmentRow{}, errors.New("no approved macOS environment row is current")
	case 1:
		return current[0], nil
	}
	return product.EnvironmentRow{}, fmt.Errorf("%d approved macOS environment rows are current, at most one may be", len(current))
}

// remotePinFacts are the facts of a pin of the remote tool t: the current approved row, as the pin's product names its identity, in
// place of an image. A pin that names another row or another environment digest than the one selected is refused.
func remotePinFacts(pin *product.Pin, t product.Tool, binary string) (product.PinFacts, error) {
	if pin.Remote == nil {
		return product.PinFacts{}, fmt.Errorf("the pin of remote tool %q has no way to name its environment", t.Name)
	}
	row, err := currentEnvironment()
	if err != nil {
		return product.PinFacts{}, err
	}
	r, err := pin.Remote(row, t)
	if err != nil {
		return product.PinFacts{}, err
	}
	if r.Row != row.Name || r.Environment != row.EnvironmentDigest {
		return product.PinFacts{}, fmt.Errorf("the pin names row %q with environment digest %q, not the current row %q", r.Row, r.Environment, row.Name)
	}
	return t.RemotePinFacts(r, binary), nil
}
