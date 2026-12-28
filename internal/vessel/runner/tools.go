package runner

import (
	"context"
	"os/exec"
	"strings"
	"time"

	"underswell/internal/vessel/executor"
	"underswell/internal/vessel/wire"
)

// ProbeTools probes every configured tool with its version argv: its path on the configured PATH and the
// first line it prints. A tool not found is reported with an empty path.
func (c Config) ProbeTools() []wire.Tool {
	var out []wire.Tool
	for _, t := range c.Tools {
		tool := wire.Tool{Name: t.Name}
		if p, err := executor.Resolve(t.Name, "/", c.Path); err == nil && len(t.VersionArgv) > 0 {
			tool.Path = p
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			b, _ := exec.CommandContext(ctx, p, t.VersionArgv[1:]...).CombinedOutput()
			cancel()
			tool.VersionLine, _, _ = strings.Cut(string(b), string(rune(10)))
		}
		out = append(out, tool)
	}
	return out
}
