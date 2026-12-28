package engine

import (
	"context"
	"fmt"
	"strings"

	"underswell/internal/sandbox"
)

// CheckRuntimes is the start check of the configured runtimes: before the sequencer and the engine
// start, each runtime's identity and proxy images and its session volume must be on the daemon. A
// ref named by digest must resolve to that image id; a ref named by tag is checked for presence
// only. It reads metadata only, never a volume's content.
func (e *Engine) CheckRuntimes(ctx context.Context) error {
	for _, r := range runtimesOf(e.cfg) {
		for _, ref := range []string{r.IdentityImage, r.ProxyImage} {
			res, err := e.cfg.Docker.Run(ctx, nil, "image", "inspect", "--format", "{{.Id}}", ref)
			if err != nil {
				return fmt.Errorf("engine: the %s runtime's image %s is not on the daemon: %w", r.Runtime.Name(), ref, err)
			}
			if at := strings.LastIndex(ref, "@"); sandbox.ImageByDigest(ref) && strings.TrimSpace(res.Stdout) != ref[at+1:] {
				return fmt.Errorf("engine: the %s runtime's image %s resolves to %s", r.Runtime.Name(), ref, strings.TrimSpace(res.Stdout))
			}
		}
		for slot := 1; slot <= e.slotCount(); slot++ { // each execution slot's own session (lanes B)
			v := sandbox.SessionVolumeFor(r.Runtime.SessionVolume(), slot)
			if _, err := e.cfg.Docker.Run(ctx, nil, "volume", "inspect", "--format", "{{.Name}}", v); err != nil {
				return fmt.Errorf("engine: the %s runtime's session volume %s is not on the daemon: %w", r.Runtime.Name(), v, err)
			}
		}
	}
	return nil
}
