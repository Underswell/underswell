package sourcedriver

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
)

// Main is uw-source: it parses the two flags, prepares the work tree and prints the report as
// one JSON line. It exits 2 on a bad argument (no Git command runs), 1 when the preparation
// fails, 0 on success. path is the image's PATH, handed to every Git child.
func Main(args []string, ps Paths, path string, stdout, stderr io.Writer) int {
	a, err := ParseArgs(args)
	if err != nil {
		fmt.Fprintln(stderr, "uw-source:", err)
		return 2
	}
	rep, err := Prepare(context.Background(), ps, a, FixedEnv(path))
	if err != nil {
		fmt.Fprintln(stderr, "uw-source:", err)
		return 1
	}
	if err := json.NewEncoder(stdout).Encode(rep); err != nil {
		fmt.Fprintln(stderr, "uw-source:", err)
		return 1
	}
	return 0
}
