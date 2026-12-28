//go:build darwin

package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"syscall"
)

// pinsHost fills pinHost with the real sources of this macOS machine. Nothing here links
// CoreFoundation or Security: the facts come from sysctl, files and two fixed programs.
func pinsHost() (pinHost, error) {
	return pinHost{
		getenv: os.Getenv,
		workspace: func() (string, error) {
			wd, err := os.Getwd()
			if err != nil {
				return "", err
			}
			return filepath.EvalSymlinks(wd)
		},
		account: func() (string, int, error) {
			uid := os.Getuid()
			u, err := user.LookupId(fmt.Sprint(uid))
			if err != nil {
				return "", 0, err
			}
			return u.Username, uid, nil
		},
		helper:    os.Executable,
		resolve:   filepath.EvalSymlinks,
		lookPath:  lookOnPath,
		hashFile:  hashFile,
		hashTree:  hashTree,
		sysctl:    syscall.Sysctl,
		firstLine: firstLine,
		ops:       realPinOps(),
	}, nil
}

// firstLine runs one program and returns the first line of its output; a failure or no output is an error.
func firstLine(argv ...string) (string, error) {
	out, err := exec.Command(argv[0], argv[1:]...).Output()
	if err != nil {
		return "", err
	}
	scan := bufio.NewScanner(bytes.NewReader(out))
	if !scan.Scan() || scan.Text() == "" {
		return "", errors.New(argv[0] + " printed no first line")
	}
	return scan.Text(), nil
}
