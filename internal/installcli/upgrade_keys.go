package installcli

import (
	"fmt"
	"slices"
	"strings"

	"underswell/internal/startcheck"
)

// sqlAssignmentKeys is the current revision's id and the product/role of each of its entries, or "-"
// when none is stored. It names the view the start check reads, never the revisions' table.
const sqlAssignmentKeys = "select coalesce((select id || ' ' || coalesce((select string_agg((e->>'product') || '/' || (e->>'role'), ' ')" +
	" from jsonb_array_elements(c.entries) e), '') from uw.model_assignment_current c), '-')"

// coveredKeys is V8 for every key of this release: its server, run from its own application image
// in a one-shot container with no network, prints the keys its start check wants
// (startcheck.KeysFlag); the stored revision has an entry for each, or none is stored (the server
// starts then). The upgrade runs it before anything stops and again at M1 with the application
// stopped, before anything is migrated.
func (u *upgradeRun) coveredKeys() error {
	res, err := must(u.ctx, u.env.Runner, "read the model assignment keys of "+version, docker("run", "--rm", "--network=none",
		"--entrypoint="+serverPath, u.env.Images.App, startcheck.KeysFlag))
	if err != nil {
		return err
	}
	keys := strings.Fields(res.Stdout)
	if len(keys) == 0 {
		return fmt.Errorf("the server of %s names no model assignment key", version)
	}
	text, err := sqlText(u.ctx, u.env, "read the model assignment's keys", sqlAssignmentKeys)
	if err != nil {
		return err
	}
	if text == "-" {
		u.say("keys: no model assignment is stored; the server of %s starts on its defaults", version)
		return nil
	}
	have := strings.Fields(text)
	if len(have) == 0 || strings.Trim(have[0], "0123456789") != "" {
		return fmt.Errorf("read the model assignment's keys: the database answered %q", text)
	}
	var missing []string
	for _, k := range keys {
		if !slices.Contains(have[1:], k) {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("the current model assignment (revision %s) has no entry for %s, and the server of %s does not start without them: store a revision that has them (docs/install.md, Upgrade and roll back), then run the upgrade again",
			have[0], strings.Join(missing, ", "), version)
	}
	u.say("keys: the current model assignment (revision %s) has an entry for each of the %d keys of %s", have[0], len(keys), version)
	return nil
}
