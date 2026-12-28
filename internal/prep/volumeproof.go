package prep

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"underswell/internal/sandbox"
)

// absentAnswer is Docker's exact answer for a volume that does not exist, as internal/installcli/seed.go reads it: exit
// status 1 and the one line "Error response from daemon: get <name>: no such volume", whatever its case. Anything else is
// no answer.
func absentAnswer(res sandbox.Result, vol string) bool {
	return res.ExitCode == 1 && strings.EqualFold(strings.TrimSpace(res.Stderr), "Error response from daemon: get "+vol+": no such volume")
}

// VolumeLabels reads a volume's labels. Only the exact answer for a missing volume is absence: an inspect that fails any
// other way, a cancelled context included, is an error and no answer, so that nobody reads it as "nothing is there".
func VolumeLabels(ctx context.Context, d sandbox.Docker, vol string) (labels map[string]string, absent bool, err error) {
	res, err := d.Run(ctx, nil, "volume", "inspect", "--format={{json .Labels}}", vol)
	if err != nil {
		switch {
		case ctx.Err() != nil:
			return nil, false, ctx.Err()
		case absentAnswer(res, vol):
			return nil, true, nil
		}
		return nil, false, errors.New("prep: the volume " + vol + " could not be inspected: " + strings.TrimSpace(res.Stderr))
	}
	labels = map[string]string{}
	if err := json.Unmarshal([]byte(strings.TrimSpace(res.Stdout)), &labels); err != nil {
		return nil, false, errors.New("prep: the labels of the volume " + vol + " are unreadable")
	}
	return labels, false, nil
}

// LabelsHold says whether have carries every label of want with its value.
func LabelsHold(have, want map[string]string) bool {
	for k, v := range want {
		if got, ok := have[k]; !ok || got != v {
			return false
		}
	}
	return true
}
