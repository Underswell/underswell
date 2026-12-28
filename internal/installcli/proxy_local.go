package installcli

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// inspectImage is the daemon's id of the image ref: empty with no error only when the daemon says it has no such
// image; any other failure of the inspection is an error and is never read as absence.
func inspectImage(ctx context.Context, env Env, ref string) (string, error) {
	res, err := env.Runner.Run(ctx, docker("image", "inspect", "--format", "{{.Id}}", ref))
	if err != nil {
		return "", err
	}
	if res.Exit == 0 {
		return strings.TrimSpace(res.Stdout), nil
	}
	if strings.Contains(strings.ToLower(res.Stderr), "no such image") {
		return "", nil
	}
	return "", fmt.Errorf("docker image inspect %s exited %d: %s", ref, res.Exit, lastLine(res.Stderr))
}

// localProxy is the proxy image p's login opens: the release table's, with no command, for a provider with
// no allowlist; else one built here FROM the table's codex proxy, named as localBase names an image, with
// only /allowlist replaced.
func localProxy(ctx context.Context, env Env, p provider) (string, error) {
	table := p.proxy(env.Images)
	if len(p.Allowlist) == 0 {
		return table, nil
	}
	tag := "uw-proxy-" + p.Name + ":" + table[len(table)-12:]
	id, err := inspectImage(ctx, env, tag)
	if err != nil {
		return "", err
	}
	if id == "" {
		local, from := localBase(table)
		if _, err := must(ctx, env.Runner, "name the proxy base on this machine", docker("tag", table, local)); err != nil {
			return "", err
		}
		input, err := contextTar([]contextFile{
			{"Dockerfile", []byte("FROM " + from + newline + "COPY --chmod=0444 allowlist /allowlist" + newline)},
			{"allowlist", []byte(strings.Join(p.Allowlist, newline) + newline)}})
		if err != nil {
			return "", err
		}
		build := docker("build", "--quiet", "--tag", tag, "-")
		build.Stdin = input
		if _, err := must(ctx, env.Runner, "build the "+p.Name+" proxy image", build); err != nil {
			return "", err
		}
		if id, err = inspectImage(ctx, env, tag); err != nil {
			return "", err
		}
	}
	ref := "uw-proxy-" + p.Name + "@" + id
	same := false
	if imagePattern.MatchString(ref) {
		got, err := inspectImage(ctx, env, ref)
		if err != nil {
			return "", err
		}
		same = got == id
	}
	if !same {
		return "", errors.New("the daemon does not name the image it built by its digest: turn on its containerd image store, then run the command again")
	}
	return ref, nil
}
