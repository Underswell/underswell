//go:build darwin

package main

import (
	"context"
	"errors"
	"os/exec"
	"time"
)

// On macOS the helper has the verbs sweep and census, and the usage names them.
var sysvVerbOn = true

const sysvUsage = " | sweep | census"

const (
	ipcsProgram  = "/usr/bin/ipcs"
	sysvMaxBytes = 1 << 20
	sysvTimeout  = 15 * time.Second
)

// sysvAccount is the installed job account this helper runs as.
func sysvAccount() (string, uint32, error) {
	name, uid, ok := ownJobAccount()
	if !ok {
		return "", 0, errors.New("the helper is not running as an installed job account")
	}
	return name, uid, nil
}

// sysvList runs the fixed program ipcs -a with an empty environment and returns its listing.
func sysvList() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), sysvTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, ipcsProgram, "-a")
	cmd.Env = []string{}
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	if len(out) > sysvMaxBytes {
		return "", errors.New("the ipcs listing is too large")
	}
	return string(out), nil
}
