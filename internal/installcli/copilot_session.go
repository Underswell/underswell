package installcli

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// readCopilot says what the volume holds: the token's day and its mark, "" for a token with none.
// A volume that is not there is not made. No answer is an error, never "no token".
func readCopilot(ctx context.Context, env Env, volume string) (there bool, day, mark string, err error) {
	res, err := env.Runner.Run(ctx, docker("volume", "inspect", volume))
	if err != nil {
		return false, "", "", err
	}
	if res.Exit != 0 {
		if strings.Contains(strings.ToLower(res.Stderr), "no such volume") {
			return false, "", "", nil
		}
		return false, "", "", fmt.Errorf("docker volume inspect %s exited %d: %s", volume, res.Exit, lastLine(res.Stderr))
	}
	res, err = must(ctx, env.Runner, "read the Copilot sign-in's mark", copilotContainer(env, volume, true, false, copilotReadScript))
	if err != nil {
		return false, "", "", err
	}
	f := strings.Fields(res.Stdout)
	switch {
	case len(f) == 1 && f[0] == "UW-COPILOT:none":
		return true, "", "", nil
	case len(f) == 3 && f[0] == "UW-COPILOT:token":
		if !markPattern.MatchString(f[2]) {
			f[2] = ""
		}
		return true, f[1], f[2], nil
	}
	return false, "", "", errors.New("the Copilot sign-in's volume gave no answer: nothing was changed")
}

// copilotState compares the slot's volume with its record.
func copilotState(ctx context.Context, env Env, slot int) (held copilotHeld, day string, err error) {
	s, found, err := loadSession(env.StateDir, copilotVendor.Name, slot)
	if err != nil {
		return copilotNone, "", err
	}
	there, day, mark, err := readCopilot(ctx, env, copilotVendor.inSlot(slot).Volume)
	switch {
	case err != nil:
		return copilotNone, "", err
	case !there:
		return copilotLost, "", nil
	case day == "":
		return copilotNone, "", nil
	case !found || mark == "" || mark != s.Mark:
		return copilotOther, day, nil
	}
	return copilotOurs, day, nil
}
