package installcli

import "fmt"

// chooseConsole prints the console the installation serves at /app/, places and records a console v2 bundle (DIR and
// its DIGEST), or drops the record (default); the next start mounts the placed copy read-only and passes the server
// its two flags. It only records, as underswell limits does: a running installation keeps its console until
// underswell down and underswell up.
func chooseConsole(std IO, env Env, c Command) error {
	switch {
	case c.Flag == "release":
		return installConsole(std, env, c.Folder, c.Value)
	case c.Folder != "":
		dir, err := placeCopy(env.DataDir, c.Folder, c.Value, false)
		if err == nil {
			err = markYours(env.StateDir, c.Value)
		}
		if err == nil {
			err = saveWord(env.StateDir, consoleRecord, c.Value)
		}
		if err != nil {
			return err
		}
		fmt.Fprintln(std.Stdout, "console:", c.Value, "placed in", dir, "and recorded; next: underswell down, underswell up")
	case c.Value == "default":
		if err := markDropped(env.StateDir); err != nil {
			return err
		}
		if err := saveWord(env.StateDir, consoleRecord, ""); err != nil {
			return err
		}
		fmt.Fprintln(std.Stdout, "console: default recorded; next: underswell down, underswell up")
	default:
		// A record that cannot be read is said, never taken for no console.
		_, _, err := LoadConsole(env.StateDir, env.DataDir)
		if err == nil {
			_, err = loadOrigin(env.StateDir)
		}
		if err != nil {
			return err
		}
		if env.Images.Console == "" {
			fmt.Fprintln(std.Stdout, "console: default (the embedded page and console v1)")
			return nil
		}
		fmt.Fprintln(std.Stdout, "console:", env.Images.Console, "in", env.Images.ConsoleDir)
	}
	return nil
}
