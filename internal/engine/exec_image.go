package engine

import "underswell/internal/sandbox"

// IsImageID says whether s is an image id as the daemon prints it: sha256:<64 hex>.
func IsImageID(s string) bool { return coreID.MatchString(s) }

// ExecutionImage is the image the sandbox engine runs for a task that names no image of its own: the image id the
// daemon held for the server's default image when the server started (resolved), when that default image is named by a
// mutable reference (a tag, an image id, a short id; --project-dir mode), and the configured reference itself when it
// is named by digest (--project-volume mode requires it; a digest names one manifest for good) or when no id was
// resolved. Binding the run to the id makes the image the server checked against the core image the image it runs: a
// tag that names another image later changes neither (B2a round 6).
func ExecutionImage(configured, resolved string) string {
	if resolved != "" && IsImageID(resolved) && !sandbox.ImageByDigest(configured) {
		return resolved
	}
	return configured
}

// ExecImage is ExecutionImage of this server's Dynamic: the image its sandbox engine runs for configured, the server's default image.
// A nil Dynamic (no core image) keeps the configured reference.
func (d *Dynamic) ExecImage(configured string) string {
	if d == nil {
		return configured
	}
	return ExecutionImage(configured, d.DefaultID)
}
