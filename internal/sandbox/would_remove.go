package sandbox

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// wouldIDPattern is the whole ID of a container.
var wouldIDPattern = regexp.MustCompile("^[0-9a-f]{64}$")

// removeWould removes the container that a read created, by the ID that Docker wrote for it. A read that created none
// removes nothing. The container can be gone already, so a failure is only logged.
func (e *Engine) removeWould(ctx context.Context, attempt, cidFile string) {
	id, err := os.ReadFile(cidFile)
	if err != nil || !wouldIDPattern.Match(id) {
		return
	}
	stop, done := detached(ctx)
	defer done()
	rm := []string{"rm", "--force", string(id)}
	fmt.Fprintf(e.Log, "cleanup (actor: %s, would-read %s): docker %s\n", e.Actor, attempt, strings.Join(rm, " "))
	if _, err := e.Docker.Run(stop, nil, rm...); err != nil {
		fmt.Fprintf(e.Log, "would-read %s: removing the reader: %v\n", attempt, err)
	}
}
