package installcli

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// switchLink points link at target in one step: a new link under a temporary name of its own, renamed over
// the old one, then the directory synced. The old link or file is replaced whole or not at all.
func switchLink(link, target string) error {
	dropLeft(link, filepath.Dir(filepath.Dir(target)))
	tail := make([]byte, 8)
	rand.Read(tail)
	tmp := fmt.Sprintf("%s.new-%x", link, tail)
	if err := os.Symlink(target, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, link); err != nil {
		os.Remove(tmp)
		return err
	}
	return syncDir(filepath.Dir(link))
}

var leftLink = regexp.MustCompile(`^\.new-[0-9a-f]{16}$`)

// dropLeft takes away a link that an interrupted switch left: under a temporary name exactly as switchLink makes it,
// and to a program of Underswell's releases.
func dropLeft(link, releases string) {
	beside, _ := os.ReadDir(filepath.Dir(link)) // a failure here is told by the switch itself
	for _, e := range beside {
		path := filepath.Join(filepath.Dir(link), e.Name())
		to, err := os.Readlink(path) // an error for what is no link
		tail, near := strings.CutPrefix(path, link)
		if near && leftLink.MatchString(tail) && err == nil && to == filepath.Join(releases, filepath.Base(filepath.Dir(to)), "underswell") {
			os.Remove(path)
		}
	}
}

// syncDir makes a rename in dir durable.
func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

// linkedVersion is the release the command's link names: DataDir/releases/VERSION/underswell. A
// link elsewhere, or no link, is an error.
func linkedVersion(env Env) (string, error) {
	target, err := os.Readlink(env.Link)
	if err != nil {
		return "", fmt.Errorf("%s is not a link to a placed release: %w", env.Link, err)
	}
	v := filepath.Base(filepath.Dir(target))
	if filepath.Base(target) != "underswell" || target != filepath.Join(releaseDir(env, v), "underswell") || !versionPattern.MatchString(v) {
		return "", fmt.Errorf("%s links to %s, not to a placed release", env.Link, target)
	}
	return v, nil
}
