package installcli

import (
	"context"
	"fmt"
	"strings"
)

// deliverContainer is the delivery watch of the composition.
const deliverContainer = "uwinstall-deliver-1"

// deliveryStatus prints what the delivery watch last said, read from the last line of its
// log: the last delivery's result with its landed commit (what the person did in the folder
// since is not looked at), a kept branch with the command to run, a missing folder, or a
// failure that is being tried again.
func deliveryStatus(ctx context.Context, std IO, env Env, p Registration, running bool) error {
	if !running {
		fmt.Fprintln(std.Stdout, "delivery: not running; next: underswell up")
		return nil
	}
	res, err := must(ctx, env.Runner, "read the delivery's log", docker("logs", "--tail", "1", deliverContainer))
	if err != nil {
		return err
	}
	line := strings.TrimSpace(res.Stdout)
	state, reason, _ := strings.Cut(line, " ")
	said, next := "", ""
	switch state {
	case "":
		said = "starting"
	case "missing":
		said, next = "folder missing: "+p.Folder+" holds no Git repository now; nothing is delivered", "bring the folder back, then underswell up"
	case "failed":
		said = "failed, and tried again by itself: " + reason
	default:
		if said, next, err = describeDelivery(p, line); err != nil {
			return err
		}
		said = "of the landed commit " + strings.Fields(line)[1] + ": " + said
	}
	fmt.Fprintln(std.Stdout, "delivery:", said)
	if next != "" {
		fmt.Fprintln(std.Stdout, "     next: "+next)
	}
	return nil
}
