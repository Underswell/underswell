package executor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"time"
)

const (
	sysvHelper     = "/usr/local/libexec/uw-vessel-job"
	sysvVerbBounds = 20 * time.Second
)

// sysvHelperArgs is the fixed command that runs one housekeeping verb as the role's job account: no
// job-supplied word, no login context, no user service lookup.
func sysvHelperArgs(job, verb string) []string {
	return []string{"-n", "-u", job, "--", sysvHelper, verb}
}

// runSysvVerb runs the helper verb through sudo with an empty environment and returns its output.
var runSysvVerb = func(args []string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), sysvVerbBounds)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/sudo", args...)
	cmd.Env = []string{}
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// SystemVCensus has the role's job account sweep its System V shared memory, semaphore sets and
// queues by owner or creator, then list what remains. It acts only as the role's service, with both
// accounts installed (resolvePair). A nil error with no lines is a clean census; any error, any output
// of the sweep, or any line, means the account is not clean.
func SystemVCensus(role string) ([]string, error) {
	if runtime.GOOS != "darwin" {
		return nil, errors.New("the System V census is only supported on Darwin")
	}
	return sysvCensusWith(role, runSysvVerb)
}

func sysvCensusWith(role string, run func(args []string) ([]byte, error)) ([]string, error) {
	pair, err := PairForRole(role)
	if err != nil {
		return nil, err
	}
	if _, _, err := resolvePair(role, accountLookup, os.Getuid(), os.Geteuid()); err != nil {
		return nil, err
	}
	swept, err := run(sysvHelperArgs(pair.Job, "sweep"))
	if err != nil {
		return nil, fmt.Errorf("system V sweep: %w", err)
	}
	if len(swept) != 0 {
		return nil, fmt.Errorf("system V sweep printed %d bytes, it prints nothing", len(swept))
	}
	out, err := run(sysvHelperArgs(pair.Job, "census"))
	if err != nil {
		return nil, fmt.Errorf("system V census: %w", err)
	}
	return parseSysvCensus(out)
}
