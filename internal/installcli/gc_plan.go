package installcli

import "time"

// gcKeepWindow is how long a composed image is kept after it was made, used or not.
const gcKeepWindow = 7 * 24 * time.Hour

// GCInput is what the daemon says. Images are the composed images only (the listing of imageListCmd
// carries the composed label): a base toolchain image is never in it.
type GCInput struct {
	Now         time.Time
	Images      []DiskImage
	InUse       map[string]bool // ids of the images a container uses
	Protected   map[string]bool // ids never removed, such as the images of this release's table
	Volumes     []string        // the names of every volume
	Dangling    map[string]bool // the volumes no container mounts
	Ours        map[string]bool // the volumes with Underswell's dependency label
	WithVolumes bool            // the owner asked for the dependency volumes too
	ServerUp    bool            // the application runs
	Apps        []string        // the kept applications of open projects, "NAME SIZE"
	Refused     []keptRefusal   // the containers of refused turns

	Named map[string]string // id to a name of the image that the product does not write: never removed
}

// GCItem is one object to remove. Bytes is an image's size and 0 for a volume, whose size is not read.
type GCItem struct {
	Kind, Name string
	Bytes      uint64
	Age        time.Duration
}

// GCKept is one object the selection looked at and keeps, with the reason.
type GCKept struct{ Kind, Name, Why string }

// GCPlan is the selection: what goes, oldest image first and then the volumes by name, and what stays.
type GCPlan struct {
	Remove []GCItem
	Kept   []GCKept
}
