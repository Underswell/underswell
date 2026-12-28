package installcli

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"underswell/internal/toolchain"
)

var pinDigest = regexp.MustCompile("^sha256:[0-9a-f]{64}$")

// resolveToolPin is the digest of the policy's tag for an ecosystem version on this daemon: the tag is pulled, then the
// digest the daemon recorded for that repository is read. The policy decides which tag; a version it does not allow is
// refused by name. merged is the release policy with the overlay laid on it.
func resolveToolPin(ctx context.Context, env Env, merged []byte, eco, version string) (string, error) {
	pol, err := toolchain.ParsePolicy(merged)
	if err != nil {
		return "", err
	}
	img, err := pol.Base(eco, toolchain.Need{Ecosystem: eco, What: "toolchain", Version: version, Exact: true})
	if err != nil {
		return "", err
	}
	if img.Pin != "" {
		return "", fmt.Errorf("%s %s is pinned to %s by the release policy", eco, version, img.Pin)
	}
	if _, err := must(ctx, env.Runner, "pull "+img.Ref, docker("pull", img.Ref)); err != nil {
		return "", err
	}
	res, err := must(ctx, env.Runner, "read the digest of "+img.Ref, docker("image", "inspect", "--format", "{{range .RepoDigests}}{{println .}}{{end}}", img.Ref))
	if err != nil {
		return "", err
	}
	repo := img.Ref[:strings.LastIndex(img.Ref, ":")]
	for _, line := range strings.Fields(res.Stdout) {
		name, digest, ok := strings.Cut(line, "@")
		if ok && pinDigest.MatchString(digest) && (name == repo || "docker.io/"+name == repo || "docker.io/library/"+name == repo) {
			return digest, nil
		}
	}
	return "", errors.New("the daemon holds no digest of " + img.Ref + " after the pull")
}
