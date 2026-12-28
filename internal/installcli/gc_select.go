package installcli

import (
	"slices"
	"strings"
)

// selectGC chooses the composed images no container uses that are older than the keep window and, only
// when asked and with the application down, the dependency volumes no container mounts. It never
// chooses a protected image, the tools volume or anything it was not given.
func selectGC(in GCInput) GCPlan {
	var plan GCPlan
	images := slices.Clone(in.Images)
	slices.SortFunc(images, func(a, b DiskImage) int {
		if c := a.Created.Compare(b.Created); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	for _, image := range images {
		age := in.Now.Sub(image.Created)
		switch {
		case in.Named[image.ID] != "":
			plan.Kept = append(plan.Kept, GCKept{"image", image.ID, "it has the name " + in.Named[image.ID] + ", which Underswell did not give it"})
		case in.Protected[image.ID]:
			plan.Kept = append(plan.Kept, GCKept{"image", image.ID, "it is protected"})
		case in.InUse[image.ID]:
			plan.Kept = append(plan.Kept, GCKept{"image", image.ID, "a container uses it"})
		case age <= gcKeepWindow:
			plan.Kept = append(plan.Kept, GCKept{"image", image.ID, "it is not older than 7 days"})
		default:
			plan.Remove = append(plan.Remove, GCItem{"image", image.ID, image.Bytes, age})
		}
	}
	if !in.WithVolumes {
		return plan
	}
	volumes := slices.Clone(in.Volumes)
	slices.Sort(volumes)
	for _, name := range slices.Compact(volumes) {
		switch {
		case !strings.HasPrefix(name, depsVolumePrefix):
		case !in.Ours[name]:
			plan.Kept = append(plan.Kept, GCKept{"volume", name, "Underswell did not make it; remove it yourself if you do not need it"})
		case in.ServerUp:
			plan.Kept = append(plan.Kept, GCKept{"volume", name, "the application runs"})
		case !in.Dangling[name]:
			plan.Kept = append(plan.Kept, GCKept{"volume", name, "a container mounts it"})
		default:
			plan.Remove = append(plan.Remove, GCItem{Kind: "volume", Name: name})
		}
	}
	return plan
}
