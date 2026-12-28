//go:build !windows

package main

import (
	"fmt"
	"maps"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"syscall"
	"time"
)

const (
	homeDir  = ".uw-home"
	tmpDir   = ".uw-tmp"
	swiftDir = ".uw-swift-cache"
	clangDir = ".uw-clang-cache"
)

func run(cmd command) error {
	if cmd.sdkroot != "" {
		info, err := os.Stat(cmd.sdkroot)
		if err != nil {
			return fmt.Errorf("SDK directory: %w", err)
		}
		if !info.IsDir() {
			return fmt.Errorf("SDK root %q must be a directory", cmd.sdkroot)
		}
	}

	// The service verifies the pinned APFS volume before invoking the helper.
	if err := os.Chdir(cmd.workspace); err != nil {
		return err
	}
	info, err := os.Stat(".")
	if err != nil {
		return err
	}
	workspace := info.Sys().(*syscall.Stat_t)
	if workspace.Uid != uint32(os.Getuid()) {
		return fmt.Errorf("workspace %q must be owned by %s", cmd.workspace, cmd.account)
	}
	cwd, err := syscall.Getwd()
	if err != nil {
		return err
	}

	for _, name := range []string{homeDir, tmpDir, swiftDir, clangDir} {
		if err := privateDir(name, workspace); err != nil {
			return err
		}
	}
	if cmd.cwd != "" {
		if err := os.Chdir(cmd.cwd); err != nil {
			return err
		}
		dir, err := syscall.Getwd()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(cwd, dir)
		if err != nil || !filepath.IsLocal(rel) {
			return fmt.Errorf("step directory %q must stay inside the workspace", cmd.cwd)
		}
	}
	argv := cmd.argv
	if runConfined {
		values, err := confineValues(cwd, cmd, runOS)
		if err != nil {
			return fmt.Errorf("confinement: %w", err)
		}
		if argv, err = confineArgv(values, cmd.argv); err != nil {
			return fmt.Errorf("confinement: %w", err)
		}
	}
	return runOS.exec(argv[0], argv, jobEnv(cwd, cmd))
}

// defaultPath is the PATH of a step that names none.
const defaultPath = "/usr/bin:/bin:/usr/sbin:/sbin"

// stepPath is the PATH the step runs with: the one it names or the default.
func stepPath(cmd command) string {
	if cmd.path != "" {
		return cmd.path
	}
	return defaultPath
}

func jobEnv(cwd string, cmd command) []string {
	home := filepath.Join(cwd, homeDir)
	env := []string{
		"HOME=" + home,
		"TMPDIR=" + filepath.Join(cwd, tmpDir),
		"CFFIXED_USER_HOME=" + home,
		"USER=" + cmd.account,
		"LOGNAME=" + cmd.account,
		"PATH=" + stepPath(cmd),
		"SWIFTPM_MODULECACHE_OVERRIDE=" + filepath.Join(cwd, swiftDir),
		"CLANG_MODULE_CACHE_PATH=" + filepath.Join(cwd, clangDir),
	}
	if cmd.sdkroot != "" {
		env = append(env, "SDKROOT="+cmd.sdkroot)
	}
	if cmd.lang != "" {
		env = append(env, "LANG="+cmd.lang)
	}
	if cmd.executionID != "" {
		env = append(env, "UW_EXECUTION_ID="+cmd.executionID)
	}
	for _, key := range slices.Sorted(maps.Keys(cmd.env)) {
		env = append(env, key+"="+cmd.env[key])
	}
	return env
}

func privateDir(name string, workspace *syscall.Stat_t) error {
	if err := os.Mkdir(name, 0o700); err != nil && !os.IsExist(err) {
		return err
	}
	info, err := os.Lstat(name)
	if err != nil {
		return err
	}
	stat := info.Sys().(*syscall.Stat_t)
	if !info.IsDir() || info.Mode().Perm() != 0o700 || stat.Uid != workspace.Uid || stat.Dev != workspace.Dev {
		return fmt.Errorf("%q must be a private job-owned directory on the workspace volume", name)
	}
	return nil
}

func reap(cmd command) error {
	if !cmd.killOnly {
		signal.Ignore(syscall.SIGTERM)
		if err := broadcast(syscall.SIGTERM); err != nil {
			return err
		}
		time.Sleep(cmd.grace)
	}
	// On Darwin the KILL broadcast can terminate this helper too.
	return broadcast(syscall.SIGKILL)
}

func broadcast(sig syscall.Signal) error {
	err := syscall.Kill(-1, sig)
	if err == syscall.ESRCH {
		return nil
	}
	return err
}
