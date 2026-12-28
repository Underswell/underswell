package installcli

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"underswell/internal/openresult"
)

// The inputs of the stored tasks, each as hex on its line: which are of the open mode the product's decoder says.
const sqlTaskInputs = `select encode(product_input, 'hex') from uw.tasks where product_input is not null`

// The same of the tasks with a settled attempt that succeeded: a server reads no other ones at its start.
const sqlSucceededInputs = sqlTaskInputs + ` and id in (select task_id from uw.settled_attempts where status = 'succeeded')`

// refuseStoredOpenTasks refuses, before anything stops, a rollback to a release whose server would not start on the
// tasks of the open mode that the database holds. A release that places them says OPEN_TASKS=yes, and OPEN_NAMES=yes
// when it does so with every name. The database is asked also without a local record of an open project: a task needs none.
func refuseStoredOpenTasks(ctx context.Context, env Env, older string, p placed) error {
	placed := p.Text["OPEN_TASKS"] == "yes"
	if placed && p.Text["OPEN_NAMES"] == "yes" {
		return nil
	}
	const what = "read whether the database holds tasks of the open mode"
	query, fact := sqlTaskInputs, "OPEN_TASKS"
	if placed {
		query, fact = sqlSucceededInputs, "OPEN_NAMES"
	}
	text, err := sqlText(ctx, env, what, query)
	n := 0
	for _, line := range strings.Fields(text) {
		raw, herr := hex.DecodeString(line)
		if herr != nil {
			err = errors.Join(err, errors.New(what+": the database did not answer the inputs"))
			break
		}
		if openresult.IsOpenInput(raw) && (!placed || openresult.GoNamed(raw)) {
			n++
		}
	}
	if err != nil {
		return fmt.Errorf("%w; release %s %s, so the rollback is not started", err, older,
			p.refusal(fact, "cannot work with such tasks"))
	}
	if n > 0 {
		return fmt.Errorf("the database holds %d task(s) of the open mode, and release %s %s; "+
			"nothing was changed and nothing is lost: stay on this release, or go forward with underswell upgrade VERSION",
			n, older, p.refusal(fact, "cannot work with them: it would not start"))
	}
	return nil
}
