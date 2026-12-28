// Package hostarch names the processor architectures Underswell is built for. A release's command, server and sandbox
// programs are all built for one of them, so a program's own architecture is that of its sandbox.
package hostarch

import (
	"errors"
	"runtime"
	"strconv"
)

// Arch is one architecture: Go is Go's and Docker's name for it, Machine the kernel's (uname -m).
type Arch struct{ Go, Machine string }

var (
	AMD64 = Arch{Go: "amd64", Machine: "x86_64"}
	ARM64 = Arch{Go: "arm64", Machine: "aarch64"}
)

// Here is the architecture this program was built for. A program built for another one stops at its start.
var Here = must(Of(runtime.GOARCH))

// Of is the architecture that has name as one of its two names.
func Of(name string) (Arch, error) {
	for _, a := range []Arch{AMD64, ARM64} {
		if name == a.Go || name == a.Machine {
			return a, nil
		}
	}
	return Arch{}, errors.New("hostarch: Underswell is not built for the architecture " + strconv.Quote(name))
}

func must(a Arch, err error) Arch {
	if err != nil {
		panic(err)
	}
	return a
}
