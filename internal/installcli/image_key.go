package installcli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"

	"underswell/internal/hostarch"
)

// buildKey names all that a local image is made from: each part with its length, so that no two lists
// of parts give one text.
func buildKey(parts ...string) string {
	sum := sha256.New()
	for _, p := range parts {
		fmt.Fprintf(sum, "%d:%s", len(p), p)
	}
	return hex.EncodeToString(sum.Sum(nil))
}

// identityKey is p's identity image of this release on arch: the base with its whole digest, the
// processor and the very input its build reads.
func identityKey(arch hostarch.Arch, m Images, p provider) (string, error) {
	input, err := buildInputOn(arch, m, p)
	if err != nil {
		return "", err
	}
	return buildKey(m.Base, arch.Go, input), nil
}

// proxyKey is p's local proxy image on arch: the base with its whole digest, the processor, and the
// very input its build reads, the recipe and the allowed hosts.
func proxyKey(arch hostarch.Arch, m Images, p provider) (string, error) {
	base := p.proxy(m)
	input, err := contextTar(proxyFiles(base, p))
	if err != nil {
		return "", err
	}
	return buildKey(base, arch.Go, input), nil
}

// onPlatform has the build c made for arch, the processor its key names, whatever the environment says.
func onPlatform(c Cmd, arch hostarch.Arch) Cmd {
	c.Env = append(c.Env, "DOCKER_DEFAULT_PLATFORM=linux/"+arch.Go)
	return c
}

// wholeImageID is an image's id in full.
var wholeImageID = regexp.MustCompile("^sha256:[0-9a-f]{64}$")

// exactImageID is the daemon's whole id of the image ref, or empty with no error when the daemon says
// in its own words that it has no image of that name. Any other answer is an error, never absence.
func exactImageID(ctx context.Context, env Env, ref string) (string, error) {
	res, err := env.Runner.Run(ctx, docker("image", "inspect", "--format", "{{.Id}}", ref))
	if err != nil {
		return "", err
	}
	said := strings.TrimSpace(res.Stderr) // the whole answer: another line beside the words is not absence
	if res.Exit == 0 {
		if id := strings.TrimSpace(res.Stdout); wholeImageID.MatchString(id) {
			return id, nil
		}
		return "", fmt.Errorf("docker image inspect %s gave no whole image id", ref)
	}
	if res.Exit == 1 && strings.TrimSpace(res.Stdout) == "" && said == "Error response from daemon: No such image: "+ref || res.Exit == 1 && strings.TrimSpace(res.Stdout) == "" && said == "Error: No such image: "+ref {
		return "", nil
	}
	return "", fmt.Errorf("docker image inspect %s exited %d: %s", ref, res.Exit, said)
}

// builtFor says whether recorded (repo@digest) is the image that the daemon holds under repo:key, the
// name of this release's build of it. No such image, or another digest: it is to be built again.
func builtFor(ctx context.Context, env Env, repo, key, recorded string) (bool, error) {
	id, err := exactImageID(ctx, env, repo+":"+key)
	if err != nil || id == "" {
		return false, err
	}
	return recorded == repo+"@"+id, nil
}
