package engine

import (
	"time"

	"underswell/internal/product"
)

// When a phase attempt fails, the ledger keeps a bounded patch, the final commit's change against the attempt's base,
// read before the teardown while the worktree lives and recorded at the settlement; an attempt that passes records
// nothing. Only text is kept: a binary file and a file that changes more than PatchFileLines lines are listed by path
// and size, the patch is cut at PatchBytes with a named marker, and the whole passes through internal/redact before it
// is stored. The patch is data an agent wrote: it is shown as plain text, never run.
const (
	KindFailedPatch    = "failed-patch"
	SubjectFailedPatch = "failed/patch"

	// PatchBytes bounds the patch text, its cut marker included.
	PatchBytes = 64 * 1024
	// PatchFileLines is the most lines (added plus deleted) a text file may change and still have its diff in the patch.
	PatchFileLines = 400
	// PatchCutMarker ends a patch that PatchBytes cut.
	PatchCutMarker = "[... patch cut at 65536 bytes ...]"

	patchReadBytes = 256 * 1024 // what one read of the worktree keeps
	patchMaxFiles  = 200        // the changed files read, in path order
	patchListed    = 64         // the omitted files listed by path and size
	patchTimeout   = 20 * time.Second
)

// patchOmitted is a changed file whose diff is not in the patch; Size is its size at the final commit, nil when it has none there;
// Why is "binary" or "large".
type patchOmitted struct {
	Path string
	Size *int64
	Why  string
}

// patchEntry is the failed-patch entry: base and final commits, the changed files the read saw, the patch text, whether it was cut,
// the omitted files, the changed files neither in the patch nor listed, and the problem of a read that failed.
type patchEntry struct {
	Base, Final string
	Files       int
	Patch       string
	Truncated   bool
	Omitted     []patchOmitted
	OmittedMore int
	Problem     string
}

// payload is the entry's JSON object: base, final, files, patch, patch_truncated, omitted (path, size, why), omitted_more and,
// only when a read failed, problem.
func (p *patchEntry) payload() map[string]any {
	omitted := make([]map[string]any, 0, len(p.Omitted))
	for _, o := range p.Omitted {
		omitted = append(omitted, map[string]any{"path": o.Path, "size": o.Size, "why": o.Why})
	}
	m := map[string]any{"base": p.Base, "final": p.Final, "files": p.Files, "patch": p.Patch, "patch_truncated": p.Truncated,
		"omitted": omitted, "omitted_more": p.OmittedMore}
	if p.Problem != "" {
		m["problem"] = p.Problem
	}
	return m
}

// patchEnv is the core's fixed environment with git's optional locks off and no global or system configuration.
func patchEnv() []string {
	return append(product.Env(), "GIT_OPTIONAL_LOCKS=0", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
}
