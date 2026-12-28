package sequencer

import (
	"context"
	"fmt"
	"io"
	"strconv"
)

// loggedStore writes each stop to the server log, without its reason: a reason may quote what a project or a tool wrote.
type loggedStore struct {
	Store
	log io.Writer
}

// EndPlan ends the plan and logs a stop that was stored. A log write that fails is no error: the stop stands and the
// step goes on; the failure is reported once, the way the sequencer reports its errors.
func (l loggedStore) EndPlan(ctx context.Context, planID, outcome, reason string) error {
	if err := l.Store.EndPlan(ctx, planID, outcome, reason); err != nil || outcome != "stopped" {
		return err
	}
	if _, err := fmt.Fprintln(l.log, "sequencer: plan "+planID+" "+outcome+": reason of "+strconv.Itoa(len(reason))+" bytes, not logged"); err != nil {
		fmt.Fprintln(l.log, "sequencer: the stop of plan "+planID+" is stored and not logged: "+err.Error())
	}
	return nil
}
