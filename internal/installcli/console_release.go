package installcli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"underswell/internal/webui"
)

// consoleOrigin says whose the console is: the builds that the installation's releases placed, and dropped
// after underswell console default. A console that it does not name is the user's.
const consoleOrigin = "console-release"

const dropped = "dropped"

var originPattern = regexp.MustCompile("^(sha256:[0-9a-f]{64}|dropped)( (sha256:[0-9a-f]{64}|dropped))*$")

func loadOrigin(stateDir string) ([]string, error) {
	words, err := loadWord(stateDir, consoleOrigin, originPattern)
	if err != nil {
		return nil, fmt.Errorf("the record of whose console this is cannot be read; underswell console default writes it anew: %w", err)
	}
	return strings.Fields(words), nil
}

// markYours and markDropped are written before the console record: a cut leaves the console that was there as it was.
func markYours(stateDir, digest string) error {
	from, _ := loadOrigin(stateDir) // one that cannot be read is written anew
	from = slices.DeleteFunc(from, func(w string) bool { return w == digest || w == dropped })
	return saveWord(stateDir, consoleOrigin, strings.Join(from, " "))
}

func markDropped(stateDir string) error {
	from, _ := loadOrigin(stateDir)
	if !slices.Contains(from, dropped) {
		from = append(from, dropped)
	}
	return saveWord(stateDir, consoleOrigin, strings.Join(from, " "))
}

// choice is the console in use, empty for none, and the record of whose it is.
type choice struct {
	used string
	from []string
}

func loadChoice(stateDir string) (choice, error) {
	used, err := loadWord(stateDir, consoleRecord, consolePattern)
	if err != nil {
		return choice{}, fmt.Errorf("the record of the console in use cannot be read: %w", err)
	}
	from, err := loadOrigin(stateDir)
	return choice{used: used, from: from}, err
}

// yours says that the user chose what is in use: a console no release placed, or none after he dropped it.
func (c choice) yours() bool {
	if c.used == "" {
		return slices.Contains(c.from, dropped)
	}
	return !slices.Contains(c.from, c.used)
}

// recordRelease records a release's console as in use. Whose it is goes first and names the old one with it, so that a
// cut leaves a whole choice, never a release's console that looks like the user's.
func recordRelease(stateDir string, c choice, digest string) error {
	from := []string{digest}
	if c.used != "" && c.used != digest {
		from = []string{c.used, digest}
	}
	if err := saveWord(stateDir, consoleOrigin, strings.Join(from, " ")); err != nil {
		return err
	}
	return saveWord(stateDir, consoleRecord, digest)
}

// installConsole is install.sh's placement of its release's console; what the user chose stays.
func installConsole(std IO, env Env, src, digest string) error {
	c, err := loadChoice(env.StateDir)
	if err != nil {
		return err
	}
	if c.yours() {
		fmt.Fprintln(std.Stdout, "console: the one you chose stays")
		return nil
	}
	if _, err := placeCopy(env.DataDir, src, digest, true); err != nil {
		return err
	}
	return recordRelease(env.StateDir, c, digest)
}

// namedConsole is the build of the console that the placed release v brings and its folder, both empty without one.
func namedConsole(env Env, v string) (string, string, error) {
	if _, err := os.Stat(filepath.Join(releaseDir(env, v), "SHA256SUMS")); errors.Is(err, fs.ErrNotExist) {
		return "", "", nil // no release folder: there is no console to take, and the upgrade says what is missing
	}
	p, err := readPlaced(releaseDir(env, v))
	if err != nil || p.Text["CONSOLE"] == "" {
		return "", "", err
	}
	return p.Text["CONSOLE"], filepath.Join(p.Dir, "console"), nil
}

// readyConsole is the one check of an upgrade's console, before anything is stopped, migrated or switched: the
// release's console by the program's rule, both records readable, and the copy to be used made and checked.
func readyConsole(env Env, v string) error {
	digest, src, err := namedConsole(env, v)
	if err != nil || digest == "" {
		return err
	}
	if _, err := webui.Load(src, digest); err != nil {
		return fmt.Errorf("the console of %s failed its check: %w", v, err)
	}
	c, err := loadChoice(env.StateDir)
	if err != nil || c.yours() {
		return err
	}
	_, err = placeCopy(env.DataDir, src, digest, true)
	return err
}

// switchConsole takes the console of the release v into use: readyConsole prepared it, and only the records are
// written here. What the user chose stays, and that is said.
func switchConsole(std IO, env *Env, v string) error {
	digest, _, err := namedConsole(*env, v)
	if err != nil || digest == "" {
		return err
	}
	c, err := loadChoice(env.StateDir)
	if err != nil {
		return err
	}
	if c.yours() {
		fmt.Fprintln(std.Stdout, "console: the one you chose stays; the one of "+v+" was not placed")
		return nil
	}
	if err := recordRelease(env.StateDir, c, digest); err != nil {
		return err
	}
	env.Images.Console, env.Images.ConsoleDir = digest, consolePlace(env.DataDir, digest)
	fmt.Fprintln(std.Stdout, "console: the one of "+v+" is placed")
	return nil
}
