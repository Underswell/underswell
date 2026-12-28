package installcli

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// parseImageRows reads the rows of imageListCmd. An image listed under several tags is one row; a row
// that cannot be read is refused by its text.
func parseImageRows(text string) ([]DiskImage, error) {
	var rows []DiskImage
	for _, line := range strings.Split(text, newline) {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if len(f) < 5 {
			return nil, fmt.Errorf("the image row %q has no id, size and creation time", line)
		}
		size, err := parseDockerSize(f[1])
		if err != nil {
			return nil, err
		}
		created, err := time.Parse("2006-01-02 15:04:05 -0700", strings.Join(f[2:5], " "))
		if err != nil {
			return nil, fmt.Errorf("the image row %q has no creation time: %v", line, err)
		}
		if !slices.ContainsFunc(rows, func(r DiskImage) bool { return r.ID == f[0] }) {
			rows = append(rows, DiskImage{ID: f[0], Bytes: size, Created: created})
		}
	}
	return rows, nil
}

// readDiskUse is what the two listings say Underswell holds: the composed images, the dependency
// volumes in name order and whether the tools volume exists.
func readDiskUse(images, volumes string) (DiskUse, error) {
	var use DiskUse
	var err error
	if use.Images, err = parseImageRows(images); err != nil {
		return DiskUse{}, err
	}
	for _, name := range strings.Fields(volumes) {
		switch {
		case name == toolsVolumeName:
			use.Tools = true
		case strings.HasPrefix(name, depsVolumePrefix), strings.HasPrefix(name, depsGenerationPrefix):
			use.DepsVolumes = append(use.DepsVolumes, name)
		}
	}
	slices.Sort(use.DepsVolumes)
	return use, nil
}
