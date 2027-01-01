package installcli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"underswell/internal/newer"
)

// fetchRoom is the free space a download needs; a release's files are far smaller.
const fetchRoom = 100 << 20

// fetchRelease places release next beside the installed running one with next's own install.sh (design
// B1, steps 4 to 6). Nothing downloaded runs before its sum is the listed one. A placed release is only read.
func fetchRelease(ctx context.Context, std IO, env Env, running, next string) error {
	dir := releaseDir(env, next)
	if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
		if _, err := readPlaced(dir); err != nil {
			return fmt.Errorf("the files in %s are not whole: move that folder away and run underswell upgrade again", dir)
		}
		fmt.Fprintf(std.Stdout, "%s is placed in %s already\n", next, dir)
		return nil
	}
	free, err := env.DiskFree(env.DataDir)
	if err != nil {
		return err
	}
	if free < fetchRoom {
		return fmt.Errorf("less than %d MiB free under %s: %s was not downloaded and nothing was changed", fetchRoom>>20, env.DataDir, next)
	}
	fmt.Fprintf(std.Stdout, "downloading %s and checking its files; %s still runs\n", next, running)
	address := newer.Releases + "/download/" + next // never latest: a release published meanwhile mixes nothing
	script, err := checkedScript(ctx, env, address, running, next)
	if err != nil {
		return err
	}
	// The three folders are always set, so the script never takes its own defaults.
	res, err := env.Runner.Run(ctx, Cmd{Name: "sh", Args: []string{"-s"}, Stdin: script, Env: []string{
		"UNDERSWELL_RELEASE_URL=" + address, "UNDERSWELL_DATA_DIR=" + env.DataDir, "UNDERSWELL_BIN_DIR=" + filepath.Dir(env.Link)}})
	if err != nil {
		return fmt.Errorf("sh could not be run: %w; %s still runs", err, running)
	}
	if res.Exit != 0 {
		return fmt.Errorf("%s\n%s still runs", lastLine(res.Stderr), running)
	}
	if _, err := readPlaced(dir); err != nil {
		return fmt.Errorf("%w; %s still runs", err, running)
	}
	fmt.Fprintf(std.Stdout, "%s is placed in %s\n", next, dir)
	return nil
}
