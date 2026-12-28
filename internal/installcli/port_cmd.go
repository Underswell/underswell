package installcli

import "fmt"

// choosePort prints the console's port on the host, or records another one, which the next start publishes
// after its port check. It only records: on an installation that ran before, docs/install.md says to stop it and
// remove its containers first.
func choosePort(std IO, env Env, value string) error {
	if value != "" {
		if err := SavePort(env.StateDir, value); err != nil {
			return err
		}
		fmt.Fprintln(std.Stdout, "port:", value, "recorded; next: underswell up")
		return nil
	}
	fmt.Fprintln(std.Stdout, "port:", env.Images.consolePort())
	return nil
}
