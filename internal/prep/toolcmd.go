package prep

import (
	"context"
	"errors"
	"io"

	"underswell/internal/toolchain"
)

// toolsProxyAddr is where the tools fetcher finds the tools proxy: the proxy's alias on the run's internal network and
// its port.
var toolsProxyAddr = "proxy:3128"

// RunFetchTool is the tools fetcher's command, uw-prep fetch-tool TOOL VERSION ARCHIVE: it takes the distribution
// of a released Maven or Gradle, waits for the tools proxy, and streams the distribution through it to w with
// StreamTool, all within fetchBudget. It reads no input and keeps nothing.
func RunFetchTool(ctx context.Context, w io.Writer, tool, version, archive string) error {
	d, err := toolchain.Distribution(tool, version, archive)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, fetchBudget)
	defer cancel()
	if err = waitDial(ctx, toolsProxyAddr); err != nil {
		return errors.New("the tools proxy did not start listening")
	}
	return StreamTool(ctx, clientVia(toolsProxyAddr), d, w)
}
