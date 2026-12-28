package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	"underswell/internal/engine"
	"underswell/internal/prep"
)

// regenerate is the one lock run of a dependency change: the prep recipe NodeLock on the agent's manifest and the old lock, in the attempt's
// own image, behind the deps proxy. Only npm's own exit (recipeFailed) is a refusal; any other failure is an infrastructure error. The kept
// volume is made known to this host before its lock is read, and named in the answer even when the read refuses.
func (h *depsHost) regenerate(ctx context.Context, req engine.LockRun) (engine.LockRunResult, error) {
	rec, err := prep.NodeLock("", "npm", "")
	if err != nil {
		return engine.LockRunResult{}, err
	}
	image, err := h.attemptImage(ctx, req.Attempt)
	if err != nil {
		return engine.LockRunResult{}, err
	}
	files, data := []prep.File{{Path: "package.json", Mode: "100644", Blob: gitBlob(req.Manifest)}}, map[string][]byte{"package.json": req.Manifest}
	if req.HasLock {
		files, data["package-lock.json"] = append(files, prep.File{Path: "package-lock.json", Mode: "100644", Blob: gitBlob(req.Lock)}), req.Lock
	}
	sum := sha256.Sum256([]byte(req.Attempt))
	id := "lk-" + hex.EncodeToString(sum[:12])
	run := prep.Run{ID: id, Project: h.project, ProxyImage: h.proxy, Image: image, Instance: h.instance, Limits: h.limits, Timeout: h.timeout, Recipe: rec, Data: data,
		In: prep.KeyInput{Ecosystem: "node", Tool: "npm", Recipe: rec.Version, ComposedID: image, Files: files}}
	out, err := h.prepare(ctx, run)
	if err != nil {
		if kept(err, out.Volume) { // the removal failed: the volume exists, so it is named for the engine to release
			h.issue(out.Volume)
			return engine.LockRunResult{Volume: out.Volume}, err
		}
		if ctx.Err() == nil && recipeFailed(err, rec.Version, out) {
			return engine.LockRunResult{}, &engine.DepsRefusal{Code: "resolve", Why: "npm could not resolve the dependency change: " + short(err.Error())}
		}
		return engine.LockRunResult{}, err
	}
	h.issue(out.Volume)
	if cerr := ctx.Err(); cerr != nil { // cancelled as the preparation ended: no answer, the volume named
		return engine.LockRunResult{Volume: out.Volume}, fmt.Errorf("server: the lock run was cancelled after the preparation: %w", cerr)
	}
	res := engine.LockRunResult{Volume: out.Volume, Recipe: rec.Version, RunID: id, Denied: out.Denied}
	lock, err := h.readLock(ctx, image, out.Volume)
	if cerr := ctx.Err(); cerr != nil { // cancelled during the read: its bytes are not trusted
		return engine.LockRunResult{Volume: out.Volume}, fmt.Errorf("server: the lock run was cancelled during the read of the lock: %w", cerr)
	}
	var r *prep.LockRefusal
	if errors.As(err, &r) {
		return res, &engine.DepsRefusal{Code: "lock-" + r.Code, Why: short(r.Why)}
	}
	if err != nil {
		return res, err
	}
	res.SHA256, res.Blob = lock.SHA256, lock.BlobID
	return res, nil
}
