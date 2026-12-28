// Package executor runs the steps of one UW Vessel execution: argv with no shell, an environment
// built from the runner's configuration and the job's explicit variables, logs to files, and a
// confirmed termination of every process after every outcome.
package executor

import (
	"errors"
	"path/filepath"
	"sort"
	"strings"
)

// ErrToolMissing is a command that is not an executable file on the configured PATH.
var ErrToolMissing = errors.New("tool missing")

// Env is the step's environment: PATH and LANG from the configuration, HOME and TMPDIR in the
// workspace, UW_EXECUTION_ID, the configured job variables, then the step's own. Nothing else of the
// runner's environment is passed.
func Env(path, lang, home, tmp, execID string, jobEnv, stepEnv map[string]string) []string {
	env := []string{"PATH=" + path, "LANG=" + lang, "HOME=" + home, "TMPDIR=" + tmp, "UW_EXECUTION_ID=" + execID}
	for _, m := range []map[string]string{jobEnv, stepEnv} {
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			env = append(env, k+"="+m[k])
		}
	}
	return env
}

// Resolve finds a command: a name with a path separator (native or slash) is taken relative to dir
// (or as given when absolute); a bare name is searched in the absolute directories of path. It must
// be an executable file for the platform.
func Resolve(name, dir, path string) (string, error) {
	if strings.Contains(filepath.ToSlash(name), "/") {
		return resolvePath(name, dir)
	}
	for _, d := range filepath.SplitList(path) {
		if p := filepath.Join(d, name); filepath.IsAbs(d) && executable(p) {
			return p, nil
		}
	}
	return "", ErrToolMissing
}

func resolvePath(name, dir string) (string, error) {
	if !filepath.IsAbs(name) {
		name = filepath.Join(dir, name)
	}
	if executable(name) {
		return name, nil
	}
	return "", ErrToolMissing
}
