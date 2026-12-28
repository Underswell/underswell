package tdd

import (
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"underswell/internal/product"
	"underswell/internal/vessel/wire"
)

// The server's reading of what a settled Swift run is before any test evidence is read. It holds the stored spec
// against the approved commands, the result against the spec, the runner that delivered it and its pins against the
// approved row (the shape of the three steps is in swift_remote_shape.go). Nothing calls these checks yet.

// CheckSwiftSpec compares the stored spec with the approved commands (section 2.7 item 2): the three approved argv vectors in order with no
// stdout artifact, the requirements darwin, arm64 and swift, 900 seconds, the artifacts events.jsonl and xunit.xml in order, and one
// candidate input.
func CheckSwiftSpec(x wire.Execution, approved [][]string) error {
	bad := func(what string) error { return fmt.Errorf("swift spec: %s", what) }
	switch {
	case len(approved) != 3 || len(x.Steps) != 3:
		return bad("it needs three approved commands and three steps")
	case x.Requirements.OS != "darwin" || x.Requirements.Arch != "arm64" || !slices.Equal(x.Requirements.Tools, []string{"swift"}):
		return bad("the requirements are not darwin, arm64 and the swift tool")
	case x.TimeoutSeconds != 900:
		return bad("the timeout is not 900 seconds")
	case len(x.ExpectedArtifacts) != 2 || x.ExpectedArtifacts[0].Path != "events.jsonl" || x.ExpectedArtifacts[1].Path != "xunit.xml":
		return bad("the expected artifacts are not events.jsonl and xunit.xml")
	case len(x.Inputs) != 1 || x.Inputs[0].Kind != "candidate":
		return bad("it needs one candidate input")
	}
	for i, s := range x.Steps {
		if !slices.Equal(s.Argv, approved[i]) || s.StdoutArtifact != "" {
			return bad(fmt.Sprintf("step %d is not the approved command or has a stdout artifact", i+1))
		}
	}
	return nil
}

// CheckSwiftResult is section 2.7 item 1 for a sealed result: it belongs to the execution and claim, was sealed after a confirmed
// termination, lists the expected artifacts once each (wire.Result.Check), and was measured on darwin and arm64.
func CheckSwiftResult(x wire.Execution, r wire.Result) error {
	if err := r.Check(x); err != nil {
		return fmt.Errorf("swift result: %w", err)
	}
	if r.OS != "darwin" || r.Arch != "arm64" {
		return fmt.Errorf("swift result: the runner reports %s and %s, not darwin and arm64", r.OS, r.Arch)
	}
	return nil
}

// CheckSwiftInputs requires each input the runner reports to be the spec's, by name and both digests.
func CheckSwiftInputs(x wire.Execution, r wire.Result) error {
	if len(r.Inputs) != len(x.Inputs) {
		return fmt.Errorf("swift inputs: %d reported, the spec has %d", len(r.Inputs), len(x.Inputs))
	}
	for i, in := range x.Inputs {
		if got := r.Inputs[i]; got.Name != in.Name || got.ArchiveSHA256 != in.ArchiveSHA256 || got.ContentDigest != in.ContentDigest {
			return fmt.Errorf("swift inputs: input %s is not the one in the spec", in.Name)
		}
	}
	return nil
}

// CheckSwiftRunner requires runner evidence (section 2.7 item 3): the source is the runner and the runner that delivered the result is
// the one the execution was assigned to. Registration and purpose are read by the storage layer.
func CheckSwiftRunner(source, deliveredBy, assignedTo string) error {
	if source != wire.SourceRunner || deliveredBy == "" || deliveredBy != assignedTo {
		return fmt.Errorf("swift runner: source %q, delivered by %q, assigned to %q", source, deliveredBy, assignedTo)
	}
	return nil
}

// The purposes of a Swift job and the runner role each one belongs to: phase runs on the general runner, verify on the verify runner.
const (
	swiftPurposePhase  = "phase"
	swiftPurposeVerify = "verify"
)

// CheckSwiftPins is section 2.7 item 3 for one run's pins: the execution is this one, the user is the row's job account for the purpose
// and the UID a decimal number above zero, the workspace is the execution's directory under the row's data root for the purpose,
// the measured and checked lines are the row's, and every probe was refused.
func CheckSwiftPins(p SwiftPins, row product.EnvironmentRow, x wire.Execution, purpose string) error {
	root, account := row.GeneralDataRoot, row.GeneralJobAccount
	if purpose == swiftPurposeVerify {
		root, account = row.VerifyDataRoot, row.VerifyJobAccount
	} else if purpose != swiftPurposePhase {
		return fmt.Errorf("swift pins: purpose %q is neither phase nor verify", purpose)
	}
	uid, _ := strconv.ParseUint(p.UID, 10, 32) // a syntax error gives 0 and a range error the largest value, so the formatting below refuses both
	switch {
	case p.ExecutionID != x.ExecutionID:
		return fmt.Errorf("swift pins: execution %s is not %s", p.ExecutionID, x.ExecutionID)
	case p.User != account:
		return fmt.Errorf("swift pins: user %q is not the job account %q", p.User, account)
	case uid == 0 || strconv.FormatUint(uid, 10) != p.UID:
		return fmt.Errorf("swift pins: uid %q is not a decimal number above zero", p.UID)
	case path.Clean(p.Workspace) != p.Workspace || !strings.HasPrefix(p.Workspace, root+"/") || !strings.HasSuffix(p.Workspace, "/exec/"+x.ExecutionID+"/work"):
		return fmt.Errorf("swift pins: workspace %q is not this execution's under %s", p.Workspace, root)
	}
	if err := CheckSwiftEnvironment(row, p); err != nil {
		return err
	}
	return p.Denied()
}
