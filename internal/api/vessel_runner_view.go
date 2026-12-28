package api

import (
	"encoding/json"
	"time"

	"underswell/internal/storage"
	"underswell/internal/vessel/wire"
)

// VesselContacts is the runner listener's contact board (listener.Contacts); nil while the listener is off.
type VesselContacts interface {
	Since() time.Time
	Last(runnerID string) (time.Time, string, bool)
}

// onlineWithin is how old a runner's last contact may be while it is online: one claim wait (25 s), one
// heartbeat period (10 s) and slack.
const onlineWithin = 60 * time.Second

// runnerView is one runner at the time at; its last contact is the latest of its hello, its held execution's
// claim and heartbeat and the board.
func runnerView(x storage.VesselRunnerView, contacts VesselContacts, at time.Time) map[string]any {
	var last *time.Time
	var route any
	seen := func(t *time.Time, name string) {
		if t != nil && (last == nil || t.After(*last)) {
			last, route = t, name
		}
	}
	seen(x.LastHelloAt, "hello")
	var current any
	if c := x.Current; c != nil {
		seen(c.AssignedAt, "claim")
		seen(c.HeartbeatAt, "heartbeat")
		current = map[string]any{"execution_id": c.ExecutionID, "job_id": c.JobID, "product": c.Product, "assigned_at": c.AssignedAt,
			"heartbeat_at": c.HeartbeatAt, "runner_phase": c.RunnerPhase, "cancel_requested_at": c.CancelRequestedAt}
	}
	if contacts != nil {
		if t, name, ok := contacts.Last(x.ID); ok {
			seen(&t, name)
		}
	}
	connection := "offline"
	switch {
	case x.RetiredAt != nil:
		connection = "retired"
	case x.LiveTokens == 0:
		connection = "no_live_token"
	case last == nil:
		connection = "never_connected"
	case at.Sub(*last) <= onlineWithin:
		connection = "online"
	}
	return map[string]any{"runner_id": x.ID, "name": x.Name, "registered_by": x.RegisteredBy, "registered_at": x.RegisteredAt,
		"retired_at": x.RetiredAt, "connection": connection, "last_contact_at": last, "last_contact_route": route,
		"last_hello_at": x.LastHelloAt, "report": reportView(x.Hello), "slots": 1, "busy": x.Current != nil,
		"current_execution": current, "live_tokens": x.LiveTokens, "token_expires_at": x.TokenExpiresAt}
}

// reportView is the runner's latest hello in snake case, or nil before its first.
func reportView(b []byte) any {
	var h wire.Hello
	if b == nil || json.Unmarshal(b, &h) != nil {
		return nil
	}
	tools := []map[string]any{}
	for _, t := range h.Tools {
		tools = append(tools, map[string]any{"name": t.Name, "path": t.Path, "version_line": t.VersionLine})
	}
	return map[string]any{"protocol": h.Protocol, "name": h.Name, "runner_version": h.RunnerVersion, "build_commit": h.BuildCommit,
		"binary_sha256": h.BinarySHA256, "os": h.OS, "arch": h.Arch, "kernel": h.Kernel, "free_disk_bytes": h.FreeDiskBytes, "tools": tools}
}
