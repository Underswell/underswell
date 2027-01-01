package installcli

import (
	"context"
	"fmt"
)

// copilotNotOurs says that the slot's Copilot record is usable and its volume does not hold the token it marked:
// lost, empty, another installation's, or not readable (err). With no such record it asks Docker nothing.
func copilotNotOurs(ctx context.Context, env Env, slot int) (bool, error) {
	s, found, err := loadSession(env.StateDir, copilotVendor.Name, slot)
	if err != nil || !found || !s.Usable { // a record that does not read is told by the caller's own read
		return false, nil
	}
	held, _, err := copilotState(ctx, env, slot)
	return err != nil || held != copilotOurs, err
}

// copilotLeftOut is what a start does not take as signed in: Copilot, when its sign-in does not hold; it says so.
func copilotLeftOut(ctx context.Context, std IO, env Env) []string {
	not, err := copilotNotOurs(ctx, env, 1)
	if !not {
		return nil
	}
	why := "needs sign-in; next: underswell login copilot"
	if err != nil {
		why = "left as it is: " + err.Error()
	}
	fmt.Fprintln(std.Stdout, copilotVendor.Name+":", why)
	return []string{copilotVendor.Name}
}
