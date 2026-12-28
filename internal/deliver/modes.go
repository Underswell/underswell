package deliver

import (
	"context"
	"fmt"
	"io"
	"time"

	"underswell/internal/sourcedriver"
)

// Main is uw-deliver: one line on stdout for a delivery or for the volume's commit (exit 0),
// one line on stderr for a failure (exit 1) or for arguments it does not take (exit 2, before
// any Git command). With --watch it runs until pause answers false.
func Main(args []string, ps Paths, path string, stdout, stderr io.Writer, pause func(time.Duration) bool) int {
	mode, ref, err := ParseArgs(args)
	if err != nil {
		fmt.Fprintln(stderr, "uw-deliver:", err)
		return 2
	}
	env, line := sourcedriver.FixedEnv(path), ""
	switch mode {
	case watchFlag:
		Watch(ps, ref, env, stdout, pause)
		return 0
	case tipFlag:
		line, err = newDriver(context.Background(), ps, env).sourceTip(ref)
	default:
		var res Result
		res, err = Deliver(context.Background(), ps, ref, env)
		line = res.Line()
	}
	if err != nil {
		fmt.Fprintln(stderr, "uw-deliver:", err)
		return 1
	}
	fmt.Fprintln(stdout, line)
	return 0
}
