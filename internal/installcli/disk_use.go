package installcli

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// The disk Underswell's own objects use on the daemon: the images a dynamic sandbox composed, the
// dependency caches (uw-deps-PROJECT-KEY, and the generations uw-deps2-PROJECT-KEY12-RANDOM that a dynamic sandbox prepares) and the shared tools volume. The readers are pure: they read the
// text of docker image ls and docker volume ls, and the commands that make that text are built here too.
const (
	composedImageLabel   = "uw.composition" // the label a composed image carries; the lane that builds them owns the name
	depsVolumePrefix     = "uw-deps-"
	depsGenerationPrefix = "uw-deps2-" // counted here, never selected by gc: only an explicit operator command deletes a generation
	toolsVolumeName      = "uw-tools"
	imageListFormat      = "{{.ID}} {{.Size}} {{.CreatedAt}}"
)

// DiskImage is one image of the daemon: its id, its size in bytes and when it was created.
type DiskImage struct {
	ID      string
	Bytes   uint64
	Created time.Time
}

// DiskUse is what Underswell holds on the daemon.
type DiskUse struct {
	Images      []DiskImage
	DepsVolumes []string
	Tools       bool
}

// ImageBytes is the size of the composed images together.
func (u DiskUse) ImageBytes() uint64 {
	var sum uint64
	for _, i := range u.Images {
		sum += i.Bytes
	}
	return sum
}

// imageListCmd lists every image that carries label, one row per image and tag, in imageListFormat.
func imageListCmd(label string) Cmd {
	return docker("image", "ls", "--all", "--no-trunc", "--filter", "label="+label, "--format", imageListFormat)
}

// volumeListCmd lists the names of every volume.
func volumeListCmd() Cmd { return docker("volume", "ls", "--format", "{{.Name}}") }

var sizeUnits = map[string]float64{"B": 1, "kB": 1e3, "MB": 1e6, "GB": 1e9, "TB": 1e12}

// parseDockerSize reads a size as docker prints it: a decimal number and B, kB, MB, GB or TB.
func parseDockerSize(s string) (uint64, error) {
	i := strings.IndexFunc(s, func(r rune) bool { return r != '.' && (r < '0' || r > '9') })
	if i <= 0 {
		return 0, fmt.Errorf("the size %q is not a number and a unit", s)
	}
	n, err := strconv.ParseFloat(s[:i], 64)
	unit, ok := sizeUnits[s[i:]]
	if err != nil || !ok {
		return 0, fmt.Errorf("the size %q is not a number and a unit", s)
	}
	return uint64(n*unit + 0.5), nil
}
