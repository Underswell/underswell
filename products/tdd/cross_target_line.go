package tdd

import (
	"fmt"
	"io"
	"slices"
	"strings"
)

// CrossTargetPackage starts the failed package the driver writes for a cross-target GOOS whose go vet does not
// pass, then "GOOS=<goos>: " and go vet's first line. No go package path holds a space.
const CrossTargetPackage = "uw-cross-target "

// crossTargetLine is the first line go vet wrote, in file name order so that a re-run names the same one: not a "#"
// package line, without "vet: ", at most 240 bytes.
func crossTargetLine(out string, code int) string {
	var lines []string
	for _, l := range strings.Split(out, profileNL) {
		if l = strings.TrimPrefix(strings.TrimSpace(l), "vet: "); l != "" && !strings.HasPrefix(l, "#") {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		return fmt.Sprintf("go vet exited with code %d", code)
	}
	slices.Sort(lines)
	return strings.ToValidUTF8(lines[0][:min(len(lines[0]), 240)], "?")
}

func crossTargetFile(goos, line string) VitestFile {
	return VitestFile{Path: CrossTargetPackage + "GOOS=" + goos + ": " + line, Error: "the cross-target GOOS=" + goos + " does not compile: " + line}
}

func crossTargetFail(stdout io.Writer, files []VitestFile) int {
	stream, _ := ProfileStream(files, 1)
	_, _ = stdout.Write(stream)
	return 1
}
