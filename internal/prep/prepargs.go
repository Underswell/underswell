package prep

import (
	"strconv"

	"underswell/internal/toolchain"
)

// mount is a --mount of a volume at dst, read-only unless rw, at a subpath of the volume when sub is not empty.
func mount(vol, dst, sub string, rw bool) string {
	m := "--mount=type=volume,src=" + vol + ",dst=" + dst
	if sub != "" {
		m += ",volume-subpath=" + sub
	}
	if !rw {
		m += ",readonly"
	}
	return m
}

// hardening are the sandbox's hardening flags (internal/sandbox hardeningFlags) with the installation's limits, for
// every container of a preparation but its proxy; the caller adds the network.
func (r Run) hardening(role string) []string {
	l := r.Limits
	return []string{"--read-only", "--tmpfs=/tmp:rw,exec,nosuid,nodev,size=" + strconv.Itoa(l.TmpfsBytes>>20) + "m,mode=1777",
		"--cap-drop=ALL", "--security-opt=no-new-privileges", "--pids-limit=512", "--memory=" + l.Memory, "--memory-swap=" + l.Memory,
		"--cpus=" + l.CPUs, "--init", r.label(), "--label=uw.role=" + role}
}

// setupArgs fill the allowlist and the inputs volumes from the tar on standard input and give the cache volume to the
// preparation's user: offline, as root with no capability but CHOWN, extracted files owned by root.
func (r Run) setupArgs(vol string) []string {
	a := append([]string{"run", "--rm", "--interactive", "--network=none"}, r.hardening("prep-setup")...)
	return append(a, "--user=0:0", "--cap-add=CHOWN", mount(r.allow(), "/fill/allow", "", true), mount(r.inputs(), "/fill/in", "", true),
		mount(vol, "/fill/out", "", true), "--entrypoint=sh", r.image(), "-c",
		"tar -x --no-same-owner -C /fill && chown 10006:10006 /fill/out")
}

// prepareArgs run uw-prep with the bundle on standard input, as the preparation's user, on the internal network: the
// build tool mounted read-only by its subpath of the tools volume, the inputs read-only, the cache volume writable,
// the one time it is ever mounted so.
func (r Run) prepareArgs(vol string) []string {
	a := append([]string{"run", "--rm", "--interactive", "--name=" + r.box()}, r.hardening("prep")...)
	a = append(a, "--user="+PrepUser, "--network="+r.net())
	if t := r.In.Tool; t == "maven" || t == "gradle" {
		a = append(a, mount(ToolsVolume, "/opt/uw/"+t, ToolSubpath(toolchain.Dist{Tool: t, Version: r.In.ToolVersion}), false))
	}
	return append(a, mount(r.inputs(), "/uw/in", "", false), mount(vol, "/out", "", true), "--entrypoint=/usr/local/bin/uw-prep",
		r.image(), "/uw/in")
}

// listArgs give the finished cache as a tar on standard output: offline, as the preparation's user, read-only.
func (r Run) listArgs(vol string) []string {
	a := append([]string{"run", "--rm", "--network=none"}, r.hardening("prep-list")...)
	return append(a, "--user="+PrepUser, mount(vol, "/out", "", false), "--entrypoint=tar", r.image(), "-c", "-C", "/out", ".")
}
