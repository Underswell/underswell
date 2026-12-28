package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"underswell/internal/vessel/record"
	"underswell/internal/vessel/runner"
)

func init() {
	commands["preflight"] = func(args []string, out, errOut io.Writer) int { return cmdPreflight(args, out) }
}

// minFree is the free disk preflight wants under the data root.
const minFree = 2 << 30

// cmdPreflight runs in uw-vessel-preflight.service with the runner stopped: one line per check,
// exit 0 only when every check passes.
func cmdPreflight(args []string, out io.Writer) int {
	failed := 0
	line := func(name string, ok bool, detail string) {
		word := "OK  "
		if !ok {
			word, failed = "FAIL", failed+1
		}
		fmt.Fprintf(out, "%s %s: %s%s", word, name, detail, string(rune(10)))
	}
	cfg, err := load(flag.NewFlagSet("preflight", flag.ContinueOnError), args)
	line("config", err == nil, fmt.Sprint(err))
	if err != nil {
		return 1
	}
	err = checkMountBeforeWrite(cfg.Mount)
	line("mount", err == nil, cfg.Mount.Path)
	if err != nil {
		return 1
	}
	token, err := runner.ReadToken(os.Getenv("CREDENTIALS_DIRECTORY"))
	line("credential readable (not printed)", err == nil, fmt.Sprint(err))
	s, err := record.Open(cfg.StateDir())
	line("lock free and state writable", err == nil, fmt.Sprint(err))
	if failed > 0 {
		return 1
	}
	defer s.Close()
	r := &runner.Runner{Cfg: cfg, Info: runner.Info{Version: fullVersion(), Commit: commit, BinarySHA256: selfSum()}, Store: s,
		Client: runner.NewClient(cfg.ServerURL, token), Out: io.Discard, Now: time.Now, MountInfo: "/proc/self/mountinfo"}
	for _, c := range r.Preflight(context.Background(), minFree) {
		line(c.Name, c.OK, c.Detail)
	}
	if failed > 0 {
		return 1
	}
	return 0
}
