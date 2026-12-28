package prep

import (
	"context"
	"errors"

	"underswell/internal/sandbox"
)

// VolumeContent is the content digest of the files a cache volume holds, read offline and read-only by image. Any
// failure to read is an error: whether the content differs is for the caller to decide from the digest.
func VolumeContent(ctx context.Context, d sandbox.Docker, vol, key, image string, l sandbox.Limits) (string, error) {
	content, _, _, err := volumeRead(ctx, d, vol, key, image, l)
	return content, err
}

// volumeRead is VolumeContent that also returns the entries and the directories the listing holds, which the content
// digest does not show for an empty directory.
func volumeRead(ctx context.Context, d sandbox.Docker, vol, key, image string, l sandbox.Limits) (string, []Entry, []string, error) {
	if len(key) < 12 || vol == "" || image == "" {
		return "", nil, nil, errors.New("prep: no key, volume or image to read the content of")
	}
	r := Run{ID: "recheck-" + key[:12], Image: image, In: KeyInput{ComposedID: image}, Limits: l}
	es, dirs, _, err := listDirs(ctx, d, r.listArgs(vol))
	if err != nil {
		return "", nil, nil, err
	}
	content, err := ContentDigest(es)
	return content, es, dirs, err
}
