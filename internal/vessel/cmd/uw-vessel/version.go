package main

import (
	"fmt"
	"io"
	"runtime"

	"underswell/internal/vessel/wire"
)

func init() {
	commands["version"] = func(args []string, out, errOut io.Writer) int {
		fmt.Fprintf(out, "uw-vessel %s commit %s protocol %d %s %s/%s%s%s", fullVersion(), commit, wire.Protocol,
			runtime.Version(), runtime.GOOS, runtime.GOARCH, proofNote, string(rune(10)))
		return 0
	}
}

// fullVersion is the stamped version, marked when this is the proof build; the protocol is the
// compiled wire.Protocol.
func fullVersion() string { return version + proofSuffix }
