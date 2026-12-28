package engine

import (
	"encoding/json"
	"fmt"

	"underswell/internal/evidence"
	"underswell/internal/proxy"
	"underswell/internal/sandbox"
	"underswell/internal/streamwatch"
	"underswell/internal/toolserver"
)

// A4r4: every attempt records the cap its run had. (checked)
const KindRunCap = "run-cap"

// Every attempt whose selection loaded records it, second, after its run cap.
const (
	KindModelSelection    = "model-selection"
	SubjectModelSelection = "model/selection"
)

// Ledger kinds and subjects of an attempt of the engine (data-flow contract, row 11). A
// proxy decision gets its own subject, because the ledger refuses the same digest twice
// for one subject and two identical decisions are two events.
const (
	KindInitTools     = "init-tools"
	KindReportedModel = "reported-model"
	KindProxyDecision = "proxy-decision"
	KindOffending     = "offending-event"
	// KindBridgeConnection is one connection to the tool server, accepted or refused.
	KindBridgeConnection = "bridge-connection"
	// KindMCPConfig is the Codex CLI's effective MCP configuration, recorded by the identity before
	// the CLI starts.
	KindMCPConfig = "mcp-config"

	// KindCandidateSnapshot is the attempt's candidate snapshot (data-flow contract row 31): the final
	// commit, the snapshot's content digest and its volume.
	KindCandidateSnapshot = "candidate-snapshot"

	SubjectInit      = "claude-code/init"
	SubjectModel     = "claude-code/model"
	SubjectEvent     = "claude-code/event"
	SubjectMCPConfig = "codex/mcp-config"
	SubjectSnapshot  = "snapshot/final"
	subjectProxyFmt  = "proxy/%03d"
	subjectConnFmt   = "toolserver/%03d"
)

// coreKinds are the kinds the core records; no product may register one of them. The verifier
// registers them. buildKinds are the kinds only one build records: none in the production build,
// the isolation probes in the e2e build. The dynamic sandbox's toolchain resolution and dependency
// preparation are core kinds.
var coreKinds = append([]string{KindRunCap, KindSandboxLimits, KindModelSelection, KindInitTools, KindReportedModel, KindProxyDecision, KindOffending, KindBridgeConnection, KindMCPConfig, KindCandidateSnapshot, evidence.KindToolchainResolution, evidence.KindDependencyPreparation, evidence.KindDependencyLock, KindCommitChange, KindFailedPatch}, buildKinds...)

// evidenceEntries builds, in the order they are appended, every entry the runtime's setup, the
// watch and the proxy produced: the setup record (Codex's MCP configuration), the init tool list (with the MCP servers), the reported model, one entry
// per proxy decision, one per connection to the tool server, one per product tool that ran on the final commit (its own kind and subject) and the offending event when the watch fired. There is no entry for
// anything that did not happen.
func evidenceEntries(setup *SetupRecord, v streamwatch.Verdict, requested string, decisions []proxy.Decision, conns []toolserver.Connection, runs []toolRun, snap *sandbox.Snapshot) ([]evidence.Entry, error) {
	var out []evidence.Entry
	add := func(kind, subject string, payload any) error {
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		e, err := evidence.NewEntry(kind, subject, raw)
		if err != nil {
			return fmt.Errorf("%s: %w", kind, err)
		}
		out = append(out, e)
		return nil
	}
	if setup != nil {
		if err := add(setup.Kind, setup.Subject, setup.Payload); err != nil {
			return nil, err
		}
	}
	if v.InitTools != nil {
		servers := make([]json.RawMessage, len(v.InitServers))
		copy(servers, v.InitServers)
		if err := add(KindInitTools, SubjectInit, map[string]any{"tools": v.InitTools, "mcp_servers": servers}); err != nil {
			return nil, err
		}
	}
	if v.Model != "" {
		if err := add(KindReportedModel, SubjectModel, map[string]any{"model": v.Model, "requested": requested}); err != nil {
			return nil, err
		}
	}
	for i, d := range decisions {
		if err := add(KindProxyDecision, fmt.Sprintf(subjectProxyFmt, i+1), d); err != nil {
			return nil, err
		}
	}
	for i, c := range conns {
		if err := add(KindBridgeConnection, fmt.Sprintf(subjectConnFmt, i+1), c); err != nil {
			return nil, err
		}
	}
	for _, r := range runs {
		if err := add(r.tool.Kind, r.tool.Subject, r.out.Payload); err != nil {
			return nil, err
		}
	}
	if snap != nil {
		payload := map[string]any{"commit": snap.Commit, "content_digest": snap.ContentDigest, "volume": snap.Volume, "sandbox_image": snap.Image}
		if err := add(KindCandidateSnapshot, SubjectSnapshot, payload); err != nil {
			return nil, err
		}
	}
	if v.Violation != nil {
		payload := map[string]any{"reason": v.Violation.Reason, "detail": v.Violation.Detail, "event": v.Violation.EventJSON()}
		if err := add(KindOffending, SubjectEvent, payload); err != nil {
			return nil, err
		}
	}
	return out, nil
}
