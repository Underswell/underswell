package toolimage

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
)

// layers are the layer digests of a local image, base first.
func layers(ctx context.Context, d Docker, id string) ([]string, error) {
	r, err := d.Run(ctx, nil, "image", "inspect", "--format", "{{json .RootFS.Layers}}", id)
	var l []string
	if err != nil || json.Unmarshal([]byte(r.Stdout), &l) != nil || len(l) == 0 {
		return nil, errors.New("toolimage: the layers of " + id + " cannot be read")
	}
	return l, nil
}

// Build composes s and gives the composed Id. Just before the build the core gets its local tag and every local tag is
// checked against its Id; the generated Dockerfile goes on standard input, with no context, no network and no pull; an
// image of the same composition already present (its label) is reused and nothing is built, else it is built, labelled
// with the composition digest and tagged uw-composed:<its first 12 digits>. After it, the composed image's first layers
// must be the base's, in order, and the rest at most one per layer-making instruction the generator wrote (COPY, and
// WORKDIR, which creates /work): a mismatch is a refusal.
func Build(ctx context.Context, d Docker, s Spec) (string, error) {
	df, extra, err := dockerfileAndLayers(s)
	if err != nil {
		return "", err
	}
	core := CoreTag(s.CoreID)
	if _, err := d.Run(ctx, nil, "tag", s.CoreID, core); err != nil {
		return "", errors.New("toolimage: the core tag " + core + " could not be set")
	}
	tags := map[string]string{core: s.CoreID}
	for _, l := range append([]Local{s.Base}, s.Runtimes...) {
		tags[BaseTag(l.Repo, l.Digest)] = l.ID
	}
	for tag, id := range tags {
		if got, err := imageID(ctx, d, tag); err != nil || got != id {
			return "", errors.New("toolimage: the local tag " + tag + " is not the image " + id)
		}
	}
	id, err := composedImage(ctx, d, s, df)
	if err != nil {
		return "", err
	}
	base, err := layers(ctx, d, s.Base.ID)
	if err != nil {
		return "", err
	}
	got, err := layers(ctx, d, id)
	if err != nil {
		return "", err
	}
	if len(got) <= len(base) || len(got) > len(base)+extra || !slices.Equal(got[:len(base)], base) {
		return "", errors.New("toolimage: the composed image " + id + " does not start with the base's layers and only the Dockerfile's layers after them")
	}
	return id, nil
}
