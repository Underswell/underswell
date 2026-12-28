package prep

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	"underswell/internal/toolchain"
)

// fetchBudget is the whole time a tools fetch may take: the engine gives fetchArchive, the proxy's start, the fetcher's run
// and the check of the archive together, that long, and RunFetchTool gives the fetcher's own run that long (a variable
// only so that a proof can shorten it).
var fetchBudget = 15 * time.Minute

// fetchArchive fetches d into the new file path in a container of its own and gives the archive's sha256: the tools
// proxy and the fetcher run on an internal network of the run's (startProxy, fetchArgs), a toolSink takes the
// fetcher's standard output, and the archive is checked (toolSink.verify) only after the fetcher has exited 0. The
// whole fetch has fetchBudget. The run's containers, network and allowlist volume are removed whatever the outcome,
// with a context of the cleanup's own, and one that is left is an error that follows the fetch's own error, if there
// is one.
func (t *Tools) fetchArchive(ctx context.Context, id string, d toolchain.Dist, wrapperSum, path string) (sum string, err error) {
	args, err := t.fetchArgs(id, d)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, fetchBudget)
	defer cancel()
	made := false
	defer func() {
		if cerr := t.stopProxy(ctx, id); cerr != nil {
			if made {
				os.Remove(path)
			}
			sum, err = "", errors.Join(err, toolError(d, cerr))
		}
	}()
	if _, err = t.startProxy(ctx, id, d); err != nil {
		return "", err
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	made = true
	defer f.Close()
	s := &toolSink{w: f}
	c, err := t.Docker.RunStreamed(ctx, s, 4096, args...)
	if err == nil && c.ExitCode != 0 {
		err = errors.New("the fetcher exited " + strconv.Itoa(c.ExitCode) + ": " + strings.TrimSpace(string(c.Stderr)))
	}
	if err == nil {
		sum, err = s.verify(d, f, wrapperSum)
	}
	if err != nil {
		os.Remove(path)
		return "", toolError(d, err)
	}
	return sum, nil
}
