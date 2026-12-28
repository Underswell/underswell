package installcli

import "fmt"

// chooseLimits prints the installation's limits, or records others (or "default"), which the next start passes to
// the server as its flags. It only records: a running installation keeps its own until underswell down and
// underswell up.
func chooseLimits(std IO, env Env, value string) error {
	if value != "" {
		whole, err := SaveLimits(env.StateDir, value)
		if err != nil {
			return err
		}
		if whole == "" {
			whole = "default"
		}
		fmt.Fprintln(std.Stdout, "limits:", whole, "recorded; next: underswell down, underswell up")
		return nil
	}
	shown := env.Images.Limits
	if shown == "" {
		shown = "default"
	}
	fmt.Fprintln(std.Stdout, "limits:", shown)
	return nil
}
