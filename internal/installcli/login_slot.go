package installcli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"underswell/internal/sandbox"
)

// Each execution slot has its own session volume per vendor, signed in by the person: underswell login claude|codex
// --slot 2 fills uw-claude-session-2 or uw-codex-session-2. Slot 1 is today's volume and record; the server uses
// slot 2 only when it runs with --slots 2.

// inSlot is p with the session volume of the slot.
func (p provider) inSlot(slot int) provider {
	p.Volume = sandbox.SessionVolumeFor(p.Volume, slot)
	return p
}

// loginLine is the command that signs a provider's slot in.
func loginLine(name string, slot int) string {
	if slot <= 1 {
		return "underswell login " + name
	}
	return "underswell login " + name + " --slot " + strconv.Itoa(slot)
}

// slotStatus prints the last check of a provider's slot-2 login when it has one; nothing otherwise.
func slotStatus(std IO, env Env, p provider) error {
	s, found, err := loadSession(env.StateDir, p.Name, 2)
	if err != nil || !found {
		return err
	}
	last := "usable at " + s.Checked
	if !s.Usable {
		last = "not usable at " + s.Checked + "; next: " + loginLine(p.Name, 2)
	}
	fmt.Fprintln(std.Stdout, "provider "+p.Name+" slot 2: session volume "+p.inSlot(2).Volume+", last check "+last)
	return nil
}

// prepareSlotVolume creates a slot's session volume when it is missing (an installation made before lanes B) and
// gives it to the vendor's user, as init.sh does for a new installation: no network, nothing of the host mounted. A mark
// file prepare-VOLUME.pending in the state directory is written before the volume is made and removed once it is given to
// the vendor's user, so a volume made but not prepared stays marked, whoever made it (a login or an upgrade).
func prepareSlotVolume(ctx context.Context, env Env, volume string) error {
	if err := os.MkdirAll(env.StateDir, 0o700); err != nil {
		return err
	}
	mark := pendingMark(env, volume)
	if err := os.WriteFile(mark, nil, 0o600); err != nil {
		return err
	}
	if _, err := must(ctx, env.Runner, "create the volume "+volume, docker("volume", "create", volume)); err != nil {
		return err
	}
	if _, err := must(ctx, env.Runner, "prepare the volume "+volume, docker("run", "--rm", "--network=none",
		"--volume="+volume+":/session", "--entrypoint=sh", env.Images.App, "-c", "chown 10001:10100 /session && chmod 700 /session")); err != nil {
		return err
	}
	return os.Remove(mark)
}

// pendingMark is the mark file prepareSlotVolume writes before it makes a volume and removes once it is given to the vendor's user.
func pendingMark(env Env, volume string) string {
	return filepath.Join(env.StateDir, "prepare-"+volume+".pending")
}

// prepareIfAbsent prepares a volume that is not there, is marked by an interrupted preparation (see prepareSlotVolume)
// or holds nothing: docker makes a missing volume on its first use owned by root, where the vendor's user cannot write
// its credential. A volume that holds something is left as it is.
func prepareIfAbsent(ctx context.Context, env Env, volume string) error {
	res, err := env.Runner.Run(ctx, docker("volume", "inspect", volume))
	if err != nil {
		return err
	}
	mark := pendingMark(env, volume)
	if res.Exit == 0 {
		if _, err := os.Stat(mark); errors.Is(err, fs.ErrNotExist) {
			if empty, err := volumeEmpty(ctx, env, volume); err != nil || !empty {
				return err
			}
		} else if err != nil {
			return err
		}
	} else if !strings.Contains(strings.ToLower(res.Stderr), "no such volume") {
		return fmt.Errorf("docker volume inspect %s exited %d: %s", volume, res.Exit, lastLine(res.Stderr))
	}
	return prepareSlotVolume(ctx, env, volume)
}

// volumeEmpty looks into a volume that is there, read-only: whether it holds nothing. No answer is an error.
func volumeEmpty(ctx context.Context, env Env, volume string) (bool, error) {
	held, err := must(ctx, env.Runner, "look into the volume "+volume, docker("run", "--rm", "--network=none", "--entrypoint=sh",
		"--volume="+volume+":/session:ro", env.Images.App, "-c", "ls -A /session"))
	return err == nil && strings.TrimSpace(held.Stdout) == "", err
}
