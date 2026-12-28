package installcli

import (
	"context"
	"fmt"
	"strings"
)

// diskWarnFloor is the free space under which up warns: composed images and dependency caches grow.
const diskWarnFloor = 20 << 30

// diskWarning is the warning for free bytes under root, when there are fewer than diskWarnFloor.
func diskWarning(root string, free uint64) (Finding, bool) {
	if free >= diskWarnFloor {
		return Finding{}, false
	}
	return Finding{Check: "disk", Detail: "less than 20 GiB free under " + root + ": composed images and dependency caches grow with every project",
		Next: "free disk space on the file system of " + root + " before you add projects"}, true
}

// humanBytes is a size for a person: GiB with one decimal, whole MiB or KiB, bytes.
func humanBytes(b uint64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.1f GiB", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%d MiB", b>>20)
	case b >= 1<<10:
		return fmt.Sprintf("%d KiB", b>>10)
	}
	return fmt.Sprintf("%d B", b)
}

// diskLine is the status line: the space free under root and Underswell's own use.
func diskLine(root string, free uint64, use DiskUse) string {
	tools := "absent"
	if use.Tools {
		tools = "present"
	}
	return fmt.Sprintf("disk: %s free under %s; composed images: %d (%s); dependency volumes: %d; tools volume: %s",
		humanBytes(free), root, len(use.Images), humanBytes(use.ImageBytes()), len(use.DepsVolumes), tools)
}

// diskStatus prints the disk line; a reading that fails is said in the line, never as an error.
func diskStatus(ctx context.Context, std IO, env Env) {
	res, err := env.Runner.Run(ctx, docker("info", "--format", "{{.DockerRootDir}}"))
	root := strings.TrimSpace(res.Stdout)
	if err != nil || res.Exit != 0 || root == "" {
		fmt.Fprintln(std.Stdout, "disk: not read: the daemon's data directory cannot be read")
		return
	}
	free, err := env.DiskFree(root)
	if err != nil {
		fmt.Fprintln(std.Stdout, "disk: not read: the free space of "+root+" cannot be read")
		return
	}
	images, err := env.Runner.Run(ctx, imageListCmd(composedImageLabel))
	volumes, verr := env.Runner.Run(ctx, volumeListCmd())
	if err != nil || images.Exit != 0 || verr != nil || volumes.Exit != 0 {
		fmt.Fprintln(std.Stdout, "disk: "+humanBytes(free)+" free under "+root+"; Underswell's own use was not read")
		return
	}
	use, err := readDiskUse(images.Stdout, volumes.Stdout)
	if err != nil {
		fmt.Fprintln(std.Stdout, "disk: "+humanBytes(free)+" free under "+root+"; Underswell's own use was not read: "+err.Error())
		return
	}
	fmt.Fprintln(std.Stdout, diskLine(root, free, use))
	if w, ok := diskWarning(root, free); ok {
		fmt.Fprintln(std.Stdout, "disk: warning: "+w.Detail+"; next: "+w.Next)
	}
}
