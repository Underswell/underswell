package engine

import (
	"strings"

	"underswell/internal/sandbox"
)

// ImageDigest is the content digest ("sha256:<64 hex>") an image reference names by digest alone (see sandbox.ImageByDigest), and ""
// when the reference does not. Two references with the same digest name the same manifest, whatever registry or mirror
// holds it, so an identity check compares this value and never the whole reference string.
func ImageDigest(image string) string {
	if !sandbox.ImageByDigest(image) {
		return ""
	}
	return image[strings.LastIndex(image, "@")+1:]
}

// SameImageDigest says whether a and b both name an image by digest and name the same one. A reference that is not by digest
// is never the same image as anything.
func SameImageDigest(a, b string) bool {
	d := ImageDigest(a)
	return d != "" && d == ImageDigest(b)
}
