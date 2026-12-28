//go:build !windows

package runner

import (
	"fmt"
	"os"
	"strings"
)

var checkPlatformMount func(Mount) error

// CheckMount requires the configured filesystem to be mounted at m.Path.
// On Linux it reads mountinfo. On Darwin it checks the pinned APFS VolumeUUID.
func CheckMount(mountinfo string, m Mount) error {
	if checkPlatformMount != nil {
		return checkPlatformMount(m)
	}
	b, err := os.ReadFile(mountinfo)
	if err != nil {
		return fmt.Errorf("runner: mount check: %w", err)
	}
	found := ""
	for _, l := range strings.Split(string(b), string(rune(10))) {
		f := strings.Fields(l)
		sep := -1
		for i, x := range f {
			if x == "-" {
				sep = i
				break
			}
		}
		if sep < 5 || len(f) < sep+3 || f[4] != m.Path {
			continue
		}
		found = f[sep+1] + " " + f[sep+2]
	}
	if found == "" {
		return fmt.Errorf("runner: %s is not a mount point; refusing to write", m.Path)
	}
	if found != m.FSType+" "+m.Source {
		return fmt.Errorf("runner: %s is %s, want %s %s; refusing to write", m.Path, found, m.FSType, m.Source)
	}
	return nil
}

func (m Mount) checkAPFS(fsType, mountpoint, volumeUUID string, probeErr error) error {
	if probeErr != nil {
		return fmt.Errorf("runner: mount check: %w", probeErr)
	}
	if fsType != "apfs" || mountpoint == "" || mountpoint != m.Path || volumeUUID == "" || volumeUUID != m.Source {
		return fmt.Errorf("runner: %s is not the pinned APFS mount; refusing to write", m.Path)
	}
	return nil
}
