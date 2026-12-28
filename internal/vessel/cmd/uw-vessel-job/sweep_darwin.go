//go:build darwin

package main

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
)

const ipcrmProgram = "/usr/bin/ipcrm"

// sysvRemove removes one object by its ID with the fixed program ipcrm and an empty environment.
func sysvRemove(object sysvObject) error {
	ctx, cancel := context.WithTimeout(context.Background(), sysvTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, ipcrmProgram, "-"+string(object.kind), strconv.Itoa(object.id))
	cmd.Env = []string{}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %.200s", err, out)
	}
	return nil
}

// sysvHostOf is the real macOS host. Nothing here links CoreFoundation or Security: the facts come
// from two fixed programs.
func sysvHostOf() sysvHost {
	return sysvHost{account: sysvAccount, list: sysvList, remove: sysvRemove}
}
