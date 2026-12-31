package api

import (
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/sandbox"
	"underswell/internal/storage"
)

// The sandbox settings. The GET reads the current revision and the engine's last measure, writes nothing and starts no
// container; the POST (sandbox_settings_apply.go) stores a revision for a signed-in person's browser session only,
// checked before anything is read.

// SandboxSettingsPath is the sandbox settings' route.
const SandboxSettingsPath = "/api/settings/sandbox"

func (h *sandboxHandler) read(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	cur, err := h.reads.CurrentSandboxSettings(r.Context())
	if err != nil {
		h.internal(w, "read the sandbox settings", err)
		return
	}
	writeJSON(w, http.StatusOK, sandboxSettingsJSON(cur, h.measure()))
}

// sandboxSettingsJSON is the current revision (null for none), the fixed numbers and what the engine measured.
func sandboxSettingsJSON(cur storage.StoredSandboxSettings, m SandboxMeasure) map[string]any {
	var revision, disk any
	if cur.ID != 0 {
		revision = map[string]any{"id": cur.ID, "scratch_bytes": cur.ScratchBytes, "source": cur.Source, "flag_raw": cur.FlagRaw,
			"account": cur.AccountID, "reason": cur.Reason, "created_at": stamp(cur.CreatedAt)}
	}
	if d := m.Disk; d != nil {
		disk = map[string]any{"avail_bytes": d.AvailBytes, "size_bytes": d.SizeBytes, "avail_inodes": d.AvailInodes, "measured_at": stamp(d.MeasuredAt), "source": d.Source}
	}
	return map[string]any{"revision": revision, "default_scratch_bytes": sandbox.DefaultScratchBytes, "inode_limit": sandbox.ScratchInodeLimit,
		"reserve_bytes": sandbox.ScratchReserveBytes, "disk": disk, "slots": m.Slots, "room_attempts": m.RoomAttempts, "last_check": nil,
		"largest_recent_peak_bytes": m.LargestRecentPeakBytes}
}
