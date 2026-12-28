package prep

import "strings"

// NoSpace names a refusal whose output says the device was full: Docker's data root (the DockerRootDir of docker
// info) or a volume it holds ran out of space while an image was pulled, built or probed or a recipe wrote.
const NoSpace = "no-space"

// NoSpaceHint says where to look and what to do; it is the hint of the no-space class in every stage but resolve.
const NoSpaceHint = "Docker ran out of disk space: see its data root with docker info --format '{{.DockerRootDir}}', check the free space of the filesystem that holds it (docker system df shows what Docker keeps there), free some space and create the task again"

// OutOfSpace reports whether text, an error or the output of a tool, says there was no space left on the device, in
// any letter case.
func OutOfSpace(text string) bool {
	return strings.Contains(strings.ToLower(text), "no space left on device")
}
