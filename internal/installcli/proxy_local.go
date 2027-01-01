package installcli

import (
	"context"
	"errors"
	"strings"

	"underswell/internal/hostarch"
)

// proxyFiles are the build context of p's local proxy image FROM table: the recipe and the allowed hosts.
func proxyFiles(table string, p provider) []contextFile {
	_, from := localBase(table)
	return []contextFile{
		{"Dockerfile", []byte("FROM " + from + newline + "COPY --chmod=0444 allowlist /allowlist" + newline)},
		{"allowlist", []byte(strings.Join(p.Allowlist, newline) + newline)}}
}

// proxyTag names the proxy image built here for p by its build key.
func proxyTag(m Images, p provider) string {
	key, _ := proxyKey(hostarch.Here, m, p) // localProxy refuses the error before it uses the tag
	return "uw-proxy-" + p.Name + ":" + key
}

// localProxy is the proxy image p's login opens: the release table's, with no command, for a provider with
// no allowlist; else one built here FROM the table's codex proxy, named as localBase names an image, with
// only /allowlist replaced.
func localProxy(ctx context.Context, env Env, p provider) (string, error) {
	table := p.proxy(env.Images)
	if len(p.Allowlist) == 0 {
		return table, nil
	}
	if _, err := proxyKey(hostarch.Here, env.Images, p); err != nil {
		return "", err
	}
	tag := proxyTag(env.Images, p)
	id, err := exactImageID(ctx, env, tag)
	if err != nil {
		return "", err
	}
	if id == "" {
		local, _ := localBase(table)
		if _, err := must(ctx, env.Runner, "name the proxy base on this machine", docker("tag", table, local)); err != nil {
			return "", err
		}
		input, err := contextTar(proxyFiles(table, p))
		if err != nil {
			return "", err
		}
		build := docker("build", "--quiet", "--tag", tag, "-")
		build.Stdin = input
		build = onPlatform(build, hostarch.Here)
		if _, err := must(ctx, env.Runner, "build the "+p.Name+" proxy image", build); err != nil {
			return "", err
		}
		if id, err = exactImageID(ctx, env, tag); err != nil {
			return "", err
		}
	}
	ref := "uw-proxy-" + p.Name + "@" + id
	same := false
	if imagePattern.MatchString(ref) {
		got, err := exactImageID(ctx, env, ref)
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
