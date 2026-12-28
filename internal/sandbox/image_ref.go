package sandbox

import "regexp"

// imageByDigest is an image reference pinned by its content digest and nothing else: a name (with an
// optional registry host and port in front of a path) followed by @sha256:<64 hex>, never a tag.
var imageByDigest = regexp.MustCompile(
	`^[a-z0-9]+(?:[._-][a-z0-9]+)*(?:(?::[0-9]+)?(?:/[a-z0-9]+(?:[._-][a-z0-9]+)*)+)?@sha256:[0-9a-f]{64}$`)

// ImageByDigest reports whether image names an image by its digest alone (the S2 drivers and the
// project writer are in a sandbox image whose digest the owner approves by name).
func ImageByDigest(image string) bool { return imageByDigest.MatchString(image) }
