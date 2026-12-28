package tdd

import (
	"go/build/constraint"
	"path"
	"slices"
	"strings"
)

// crossTargetArch is the GOARCH each cross-target GOOS is type-checked under: every port of the image's Go toolchain
// (go tool dist list) but linux, the test step's own, with an architecture it has for that GOOS. ios is none: each of
// its ports needs external (cgo) linking, so go vet with CGO_ENABLED=0 refuses every package there.
var crossTargetArch = map[string]string{
	"aix": "ppc64", "android": "arm64", "darwin": "arm64", "dragonfly": "amd64", "freebsd": "amd64", "illumos": "amd64",
	"js": "wasm", "netbsd": "amd64", "openbsd": "amd64", "plan9": "amd64", "solaris": "amd64",
	"wasip1": "wasm", "windows": "amd64",
}

// The GOOS and GOARCH names go/build reads in a file name. A GOOS with no port (hurd, nacl, zos) is named but has no
// compiler to type-check it, so it is no cross-target.
var (
	crossTargetOS     = strings.Fields("aix android darwin dragonfly freebsd hurd illumos ios js linux nacl netbsd openbsd plan9 solaris wasip1 windows zos")
	crossTargetArches = strings.Fields("386 amd64 amd64p32 arm armbe arm64 arm64be loong64 mips mipsle mips64 mips64le mips64p32 mips64p32le ppc ppc64 ppc64le riscv riscv64 s390 s390x sparc sparc64 wasm")
)

// crossTargetNames are the GOOS a Go file names: by its _GOOS or _GOOS_GOARCH name suffix, as go/build reads it, and in
// each go:build or +build line above its package clause, negated or not.
func crossTargetNames(name string, src []byte) []string {
	var out []string
	base := strings.TrimSuffix(path.Base(name), ".go")
	if i := strings.Index(base, "_"); i >= 0 {
		l := strings.Split(base[i:], "_")
		if l[len(l)-1] == "test" {
			l = l[:len(l)-1]
		}
		n := len(l)
		if n >= 2 && slices.Contains(crossTargetOS, l[n-2]) && slices.Contains(crossTargetArches, l[n-1]) {
			out = append(out, l[n-2])
		} else if slices.Contains(crossTargetOS, l[n-1]) {
			out = append(out, l[n-1])
		}
	}
	for _, line := range strings.Split(string(src), profileNL) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "package ") {
			break
		}
		if x, err := constraint.Parse(line); err == nil {
			x.Eval(func(tag string) bool { // Eval visits every tag
				if slices.Contains(crossTargetOS, tag) {
					out = append(out, tag)
				}
				return false
			})
		}
	}
	return out
}
