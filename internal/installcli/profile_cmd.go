package installcli

import (
	"fmt"
)

// chooseProfile shows that there is no language profile to choose, refuses a profile name with the reason, or removes
// an old record (none). A selection saved by an older release is ignored by every start and never rewritten here.
func chooseProfile(std IO, env Env, name string) error {
	switch name {
	case "":
		fmt.Fprintln(std.Stdout, "profile: none ("+profileNote+")")
		fmt.Fprintln(std.Stdout, "choices: none")
		if note := savedProfileNote(env.StateDir); note != "" {
			fmt.Fprintln(std.Stdout, "note:", note)
		}
		return nil
	case "none":
		if err := SaveProfile(env.StateDir, name); err != nil {
			return err
		}
		fmt.Fprintln(std.Stdout, "profile: none recorded; next: underswell up")
		return nil
	}
	return fmt.Errorf("the language profile %q is retired: %s; underswell profile none removes an old record", name, profileNote)
}
