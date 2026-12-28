package toolimage

import (
	"context"
	"errors"
	"strconv"
	"strings"
)

// probeTool is, per ecosystem, the toolchain's probe line.
var probeTool = map[string]string{
	"jvm": say("java=$(/opt/uw/jdk/bin/java -version 2>&1 | head -n 1 | cut -d '" + dq + "' -f 2)"),
	"dotnet": "v=$(/opt/uw/dotnet/dotnet --version) || exit 1" + nl + say("dotnet=$v") + nl + "rt=$(/opt/uw/dotnet/dotnet --list-runtimes) || exit 1" +
		nl + majorsLine("runtimes", "Microsoft.NETCore.App") + nl + majorsLine("aspnet", "Microsoft.AspNetCore.App"),
	"python": say("python=$(/usr/bin/python3 -c 'import platform; print(platform.python_version())')"),
	// Node, Rust and Go: the tools sit where the base image puts them, Rust under the core's link /opt/uw/rust.
	"node": say("node=$(/usr/local/bin/node --version)") + nl + say("npm=$(/usr/local/bin/npm --version)") + nl + say("corepack=$(/usr/local/bin/corepack --version)"),
	"rust": say("rustc=$(/opt/uw/rust/bin/rustc --version)") + nl + say("cargo=$(/opt/uw/rust/bin/cargo --version)") + nl + say("cc=$([ -x /usr/bin/cc ] && echo ok)"),
	"go":   say("go=$(/usr/local/go/bin/go version)"),
}

// versionForm is a complete version of a .NET SDK or shared framework, a preview's suffix included. Go and the probe's awk
// both read it.
const versionForm = "^[0-9]+[.][0-9]+[.][0-9]+(-[0-9A-Za-z-]+([.][0-9A-Za-z-]+)*)?$"

// say is the probe's line that prints a text holding a tool's output, byte for byte: the shell's echo would read the
// backslashes in it.
func say(text string) string {
	return "printf '%s' " + dq + text + dq + "; echo"
}

// majorsLine is the probe's lines of one .NET shared framework: the versions of it in the listing the line rt= holds.
// Each version field is checked as listed, and one that is not complete, or a failing awk, ends the probe.
func majorsLine(key, framework string) string {
	return "m=$(printf '%s' " + dq + "$rt" + dq + " | awk '$1 == " + dq + framework + dq + " {if ($2 !~ /" + versionForm +
		"/) bad = 1; s = s $2 " + dq + " " + dq + "} END {if (bad) exit 1; print s}') || exit 1" + nl + say(key+"=$m")
}

// seedStep is the approved start step module-seed (internal/product/approved.go, five words) run as the sandbox runs it. Every
// composition has the empty /opt/uw/modseed its WORKDIR makes (pkg-dyn-modseed), so the step passes there; Go's seed is the mounted
// cache, which the probe has none of, so its script has no such line.
const seedStep = "cp -R -T /opt/uw/modseed /tmp/gopath && echo modseed=ok"

// git is the static git under env -i: init, add and commit, as the observers run it.
const git = "env -i HOME=/tmp GIT_AUTHOR_NAME=uw GIT_AUTHOR_EMAIL=uw@uw GIT_COMMITTER_NAME=uw GIT_COMMITTER_EMAIL=uw@uw /usr/bin/git"

// ProbeScript is the offline probe of a composed image: one key=value line per check.
func ProbeScript(eco string) string {
	return strings.Join([]string{say("git=$(/usr/bin/git --version)"), say("env=$(/usr/bin/env --version | head -n 1)"),
		say("tar=$(tar --version | head -n 1)"), say("sh=$(sh -c 'echo ok')"),
		"n=0; for b in /usr/local/bin/uw-*; do [ -x " + dq + "$b" + dq + " ] && n=$((n+1)); done; echo bins=$n",
		"cd /tmp && mkdir uwprobe && cd uwprobe && " + git + " init -q && echo x > f && " + git + " add -A && " + git + " commit -q -m probe && echo commit=ok",
		probeTool[eco]}, nl) + nl + seedLines(eco)
}

// seedLines is the probe's module-seed line of an ecosystem: none for Go.
func seedLines(eco string) string {
	if eco == "go" {
		return ""
	}
	return seedStep + nl
}

// Probe runs the probe in the composed image, offline, as the sandbox's user, with a read-only root and a /tmp tmpfs,
// under env -i; Check reads its output. A failing probe is a refusal: any error or non-zero exit, whatever its stdout holds.
func Probe(ctx context.Context, d Docker, id, eco, version string, runtimes []string) (map[string]string, error) {
	r, err := d.Run(ctx, nil, "run", "--rm", "--network=none", "--read-only", "--tmpfs", "/tmp", "--cap-drop=ALL",
		"--security-opt=no-new-privileges", "--user", "10002:10100", "--entrypoint", "/usr/bin/env", id, "-i",
		"PATH=/usr/local/bin:/usr/bin:/bin", "HOME=/tmp", "DOTNET_CLI_TELEMETRY_OPTOUT=1", "DOTNET_NOLOGO=1", "/bin/sh", "-c", ProbeScript(eco))
	if err != nil || r.ExitCode != 0 {
		return nil, errors.New("toolimage: the probe did not pass (exit " + strconv.Itoa(r.ExitCode) + "): " + strings.TrimSpace(r.Stderr))
	}
	return Check(r.Stdout, eco, version, runtimes)
}
