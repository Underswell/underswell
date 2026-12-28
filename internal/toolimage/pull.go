package toolimage

import (
	"context"
	"errors"
	"io"
	"strings"

	"underswell/internal/sandbox"
	"underswell/internal/toolchain"
)

// Docker is the part of the engine's Docker port (sandbox.Docker, unchanged) that composing uses.
type Docker interface {
	Run(ctx context.Context, stdin io.Reader, args ...string) (sandbox.Result, error)
}

// imageID is the Id of a local image; an error when there is none.
func imageID(ctx context.Context, d Docker, ref string) (string, error) {
	r, err := d.Run(ctx, nil, "image", "inspect", "--format", "{{.Id}}", ref)
	if id := strings.TrimSpace(r.Stdout); err == nil && digestForm.MatchString(id) {
		return id, nil
	}
	return "", errors.New("toolimage: no local image " + ref)
}

// Pull resolves a policy image to a digest once: it pulls the pin in pinned mode, else the tag, and takes the digest
// of the pull's own Digest line; a digest the owner denied is refused. The image is then named by its local tag,
// checked equal to the Id its digest names. Docker Hub's toomanyrequests is named.
func Pull(ctx context.Context, d Docker, img toolchain.Image, denied func(string) bool) (Local, error) {
	return PullFrom(ctx, d, img, denied, nil)
}

// PullFrom is Pull through the company's image mirror m (nil is Pull): the same tag or pin from the mirror's host and
// prefix, with a private docker configuration on a tmpfs removed as soon as the pull ends, and docker run with a
// controlled environment (EnvDocker). The digest, checks and local tag are the same. A mirror's errors hold no output
// of the pull.
func PullFrom(ctx context.Context, d Docker, img toolchain.Image, denied func(string) bool, m *Mirror) (Local, error) {
	i := strings.LastIndex(img.Ref, ":")
	if i < 0 {
		return Local{}, errors.New("toolimage: the reference " + img.Ref + " has no tag")
	}
	repo, ref := img.Ref[:i], img.Ref
	if img.Pin != "" {
		ref = repo + "@" + img.Pin
	}
	from, args, remove := repo, []string{"pull", ref}, func() error { return nil }
	run := func() (sandbox.Result, error) { return d.Run(ctx, nil, args...) }
	if m != nil {
		host, mirrored, err := m.target(repo)
		if err != nil {
			return Local{}, err
		}
		ed, ok := d.(EnvDocker)
		if !ok {
			return Local{}, errNoEnv
		}
		var dir string
		if dir, remove, err = m.open(host); err != nil {
			return Local{}, err
		}
		defer remove()
		from, ref = mirrored, mirrored+ref[len(repo):]
		args = []string{"--config", dir, "pull", ref}
		run = func() (sandbox.Result, error) { return ed.RunEnv(ctx, nil, mirrorEnv(dir), args...) }
	}
	r, err := run()
	if rerr := remove(); rerr != nil {
		return Local{}, rerr
	}
	if strings.Contains(r.Stderr, "toomanyrequests") {
		return Local{}, limited(ref, m != nil)
	}
	digest := ""
	for _, l := range strings.Split(r.Stdout, nl) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), "Digest: "); ok {
			digest = v
		}
	}
	switch {
	case err != nil || !digestForm.MatchString(digest):
		return Local{}, failed(ref, r.Stderr, m != nil)
	case img.Pin != "" && digest != img.Pin:
		return Local{}, errors.New("toolimage: the pull of " + ref + " gave another digest " + digest)
	case denied != nil && denied(digest):
		return Local{}, errors.New("toolimage: the owner denied " + repo + "@" + digest)
	}
	id, err := imageID(ctx, d, from+"@"+digest)
	if err != nil {
		return Local{}, err
	}
	tag := BaseTag(repo, digest)
	if _, err := d.Run(ctx, nil, "tag", from+"@"+digest, tag); err != nil {
		return Local{}, errors.New("toolimage: the local tag " + tag + " could not be set")
	}
	if got, err := imageID(ctx, d, tag); err != nil || got != id {
		return Local{}, errors.New("toolimage: the local tag " + tag + " is not the image " + id)
	}
	return Local{repo, digest, id}, nil
}
