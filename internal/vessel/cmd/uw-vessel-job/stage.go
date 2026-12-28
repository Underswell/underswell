package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
)

var executionIDRE = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

// parseStage reads: stage -incoming ABSDIR -execution ID. The directory is a clean absolute path named
// incoming and the id a lower-case UUID; the verb takes nothing else from its caller.
func parseStage(args []string) (command, bool) {
	if len(args) != 5 || args[1] != "-incoming" || args[3] != "-execution" || !executionIDRE.MatchString(args[4]) {
		return command{}, false
	}
	dir := args[2]
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir || filepath.Base(dir) != "incoming" {
		return command{}, false
	}
	return command{stageDir: dir, executionID: args[4]}, true
}

// stageExecution creates the stage incoming/ID, mode 0700, and nothing else. What is guaranteed: a link in the
// incoming path that exists when the verb runs (Lstat, then EvalSymlinks of the whole path) is refused before
// anything is made, an existing entry of the stage's name is an error (Mkdir never follows a link), and the new
// directory is read back by Lstat before success as exactly mode 0700 (special bits refuse). What is NOT guaranteed: the checks and the Mkdir are separate
// pathname operations, so a link swapped into an ancestor of incoming between them is not excluded by this code
// (no descriptor-relative creation); that rests on the ancestors of incoming not being writable by the job
// account, which the installer sets (recorded limit).
func stageExecution(incoming, id string) error { return stageWith(os.Mkdir, incoming, id) }

// stageWith is stageExecution with the directory maker given, so a check can make it lie and see the read-back refuse.
func stageWith(mkdir func(string, os.FileMode) error, incoming, id string) error {
	if info, err := os.Lstat(incoming); err != nil || !info.IsDir() {
		return errors.New("the incoming directory is not a directory")
	}
	if real, err := filepath.EvalSymlinks(incoming); err != nil || real != incoming {
		return errors.New("the incoming path has a link in it")
	}
	dir := filepath.Join(incoming, id)
	if err := mkdir(dir, 0o700); err != nil {
		return fmt.Errorf("cannot create the stage: %w", err)
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || (runtime.GOOS != "windows" && info.Mode() != fs.ModeDir|0o700) {
		return errors.New("the new stage is not a private directory")
	}
	return nil
}
