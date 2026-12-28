package installcli

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"underswell/internal/hostarch"
)

// The placed releases: install.sh puts each release's files in DataDir/releases/VERSION/, the
// command under the name underswell, and the command the account runs is a link to the current
// release's.

// listedFiles are a release folder's files, each with its name in SHA256SUMS on arch.
func listedFiles(arch hostarch.Arch) [][2]string {
	images := "images.txt"
	if arch == hostarch.ARM64 {
		images = "images-arm64.txt"
	}
	return [][2]string{{"underswell", "underswell-linux-" + arch.Go}, {"images.txt", images}, {"release.txt", "release.txt"}}
}

// imageNames are images.txt's names of the nine images, in the order of the linked table. A release
// placed before the core image has the first seven.
var imageNames = []string{"uw-net", "postgres", "uw-app", "uw-sandbox", "uw-proxy-codex", "uw-proxy-claude", "uw-identity-base", "uw-core", "uw-proxy-deps"}

// releaseDir is the folder of the placed release v.
func releaseDir(env Env, v string) string { return filepath.Join(env.DataDir, "releases", v) }

// placed is one release folder whose files hash to their SHA256SUMS lines.
type placed struct {
	Dir      string
	Command  string            // the command's SHA-256
	Text     map[string]string // release.txt, KEY=VALUE
	Images   []string          // images.txt's images (nine, or seven for an old release), in the order of the linked table
	Profiles map[string]string // images.txt's profile images, by name
}

// readPlaced reads and checks the release folder dir.
func readPlaced(dir string) (placed, error) {
	return readPlacedOn(hostarch.Here, dir)
}

// readPlacedOn is that for a folder placed on a machine of arch.
func readPlacedOn(arch hostarch.Arch, dir string) (placed, error) {
	p := placed{Dir: dir, Text: map[string]string{}, Profiles: map[string]string{}}
	raw, err := os.ReadFile(filepath.Join(dir, "SHA256SUMS"))
	if errors.Is(err, fs.ErrNotExist) {
		return p, fmt.Errorf("no release is placed in %s: run its install.sh first", dir)
	} else if err != nil {
		return p, err
	}
	listed := map[string]string{}
	for _, line := range strings.Split(string(raw), newline) {
		if sum, name, ok := strings.Cut(line, "  "); ok && sha256Pattern.MatchString(sum) {
			listed[name] = sum
		}
	}
	for _, f := range listedFiles(arch) {
		got, err := fileSHA256(filepath.Join(dir, f[0]))
		if err != nil || got != listed[f[1]] {
			return p, fmt.Errorf("the release files in %s are not the ones SHA256SUMS lists (%s)", dir, f[0])
		}
		if f[0] == "underswell" {
			p.Command = got
		}
	}
	return p, p.read()
}

// refusal is why a rollback to this release stands on fact: cannot, or for a command installed by hand, which
// did not say it, only that.
func (p placed) refusal(fact, cannot string) string {
	if p.Text["BOOTSTRAP"] != "yes" {
		return cannot
	}
	return "did not tell " + fact + " (it was installed by hand)"
}

// fileSHA256 is the SHA-256 of the file at path, in hex.
func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
