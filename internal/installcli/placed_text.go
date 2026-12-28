package installcli

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// read fills p from release.txt (KEY=VALUE lines) and images.txt (name, image and tag: the seven
// images in the table's order, then the profile images as uw-sandbox-NAME).
func (p *placed) read() error {
	text, err := os.ReadFile(filepath.Join(p.Dir, "release.txt"))
	if err != nil {
		return err
	}
	for _, line := range strings.Split(string(text), newline) {
		if k, v, ok := strings.Cut(line, "="); ok {
			p.Text[k] = v
		}
	}
	images, err := os.ReadFile(filepath.Join(p.Dir, "images.txt"))
	if err != nil {
		return err
	}
	for _, line := range strings.Split(string(images), newline) {
		f := strings.Fields(line)
		switch {
		case len(f) != 3:
		case strings.HasPrefix(f[0], "uw-sandbox-"):
			p.Profiles[strings.TrimPrefix(f[0], "uw-sandbox-")] = f[1]
		default:
			p.Images = append(p.Images, f[1])
		}
	}
	return nil
}

// side is the placed release as one side of the release record.
func (p placed) side() (ReleaseSide, error) {
	schema, _ := strconv.Atoi(p.Text["SCHEMA"])
	s := ReleaseSide{Version: p.Text["VERSION"], Command: p.Command, Schema: schema, Images: p.Images}
	return s, s.Check()
}
