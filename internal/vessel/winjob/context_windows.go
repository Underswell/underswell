package winjob

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

// StartSuspendedIn uses an absolute working directory and replaces the
// parent environment. Entries must be key=value with no NUL. For keys that
// match case-insensitively, the last entry wins.
func (j *Job) StartSuspendedIn(exe string, argv []string, dir string, env []string) (*windows.ProcessInformation, error) {
	return j.startIn(exe, argv, dir, env, nil)
}

// StartSuspendedIO is StartSuspendedIn with stdin on NUL and stdout and
// stderr on open files that stay the caller's.
func (j *Job) StartSuspendedIO(exe string, argv []string, dir string, env []string, stdout, stderr *os.File) (*windows.ProcessInformation, error) {
	for _, f := range []*os.File{stdout, stderr} {
		if f == nil || windows.Handle(f.Fd()) == windows.InvalidHandle {
			return nil, errors.New("winjob: stdout and stderr must be open files")
		}
	}
	std, err := openStdio(stdout, stderr)
	if err != nil {
		return nil, err
	}
	defer closeHandles(std)
	return j.startIn(exe, argv, dir, env, std)
}

func closeHandles(hs []windows.Handle) {
	for _, h := range hs {
		windows.CloseHandle(h)
	}
}

func (j *Job) startIn(exe string, argv []string, dir string, env []string, std []windows.Handle) (*windows.ProcessInformation, error) {
	if !filepath.IsAbs(dir) {
		return nil, errors.New("winjob: working directory must be absolute")
	}
	cwd, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return nil, err
	}
	block, err := environmentBlock(env)
	if err != nil {
		return nil, err
	}
	return j.startSuspended(exe, argv, launchFlags|windows.CREATE_UNICODE_ENVIRONMENT, &block[0], cwd, std)
}

// environmentBlock builds a sorted, double NUL terminated UTF-16 block.
func environmentBlock(env []string) ([]uint16, error) {
	type entry struct{ key, kv string }
	var entries []entry
	index := make(map[string]int, len(env))
	for _, kv := range env {
		key, err := normalizedEnvironmentKey(kv)
		if err != nil {
			return nil, err
		}
		if i, ok := index[key]; ok {
			entries[i].kv = kv
			continue
		}
		index[key] = len(entries)
		entries = append(entries, entry{key, kv})
	}
	slices.SortFunc(entries, func(a, b entry) int { return strings.Compare(a.key, b.key) })

	var block []uint16
	for _, e := range entries {
		block = append(block, utf16.Encode([]rune(e.kv))...)
		block = append(block, 0)
	}
	if len(entries) == 0 {
		block = append(block, 0)
	}
	return append(block, 0), nil
}

func normalizedEnvironmentKey(kv string) (string, error) {
	if strings.IndexByte(kv, 0) >= 0 {
		return "", errors.New("winjob: environment entry contains NUL")
	}
	eq := strings.IndexByte(kv, '=')
	if eq < 1 {
		return "", errors.New("winjob: environment entry must be key=value")
	}
	return strings.ToUpper(kv[:eq]), nil
}
