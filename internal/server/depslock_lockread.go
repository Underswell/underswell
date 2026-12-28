package server

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"underswell/internal/prep"
	"underswell/internal/sandbox"
)

// depsImageID is the image id a container reports: the lock run uses the image of the attempt's own sandbox, which holds node, npm and uw-prep.
var depsImageID = regexp.MustCompile("^sha256:[0-9a-f]{64}$")

// gitBlob is the git blob id of data.
func gitBlob(data []byte) string {
	h := sha1.New()
	h.Write([]byte("blob " + strconv.Itoa(len(data))))
	h.Write([]byte{0})
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

// attemptImage is the id of the image the attempt's sandbox container runs.
func (h *depsHost) attemptImage(ctx context.Context, attempt string) (string, error) {
	name := sandbox.NewSpec(attempt, "x").ContainerName()
	if !depsContainer.MatchString(name) {
		return "", fmt.Errorf("server: %q is not an attempt id", short(attempt))
	}
	res, err := h.docker.Run(ctx, nil, "inspect", "--format", "{{.Image}}", name)
	if cerr := ctx.Err(); cerr != nil { // cancelled during the command: its answer is not used
		return "", fmt.Errorf("server: the image of %s was not read: %w", name, cerr)
	}
	if id := strings.TrimSpace(res.Stdout); err != nil || !depsImageID.MatchString(id) {
		return "", fmt.Errorf("server: the image of %s is not known (docker inspect failed or answered %q)", name, short(id))
	}
	return strings.TrimSpace(res.Stdout), nil
}

// readLock reads package-lock.json once from the kept volume, offline, read-only and as the preparation's user, up to one byte over the bound.
func (h *depsHost) readLock(ctx context.Context, image, volume string) (prep.Lock, error) {
	args := []string{"run", "--rm", "--network=none", "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--pids-limit=64",
		"--memory=256m", "--user=" + prep.PrepUser, "--volume=" + volume + ":/out:ro", "--entrypoint=cat", image, "/out/package-lock.json"}
	c, err := h.docker.RunCapped(ctx, nil, prep.MaxLockBytes+1, args...)
	if err != nil || c.ExitCode != 0 {
		return prep.Lock{}, fmt.Errorf("server: the lock file could not be read from %s (docker run failed: %v, exit %d)", volume, err, c.ExitCode)
	}
	return prep.ReadLock(bytes.NewReader(c.Stdout))
}
