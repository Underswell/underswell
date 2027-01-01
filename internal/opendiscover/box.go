package opendiscover

import (
	"context"
	"errors"
	"slices"

	"underswell/internal/openimage"
)

// Images is the Box of a project's images on a daemon (piece B). Its base image must exist (openimage.Base).
type Images struct {
	Docker  openimage.Docker
	Project string
	Limits  openimage.Limits // Real: the user's --real-services
}

// Start is one of the project's containers with the tool server as its main process, with no network or with
// the listed servers cut off. It stays when it stops: only Kill removes it, once an image holds its work. One
// that an earlier job left is not touched here (openimage.Recover).
func (b Images) Start(ctx context.Context, image, container string, n Network) (string, error) {
	l := b.Limits
	l.Offline, l.Serve, l.Keep = n.None, true, true
	return b.Docker.Create(ctx, image, container, l, nil, n.Cut)
}

// Freeze keeps the container as the project's next image, which says whether the agent asks (openimage.LabelAsks).
func (b Images) Freeze(ctx context.Context, container string, cut []string, asks string) (string, error) {
	stored, err := openimage.CutChange(cut)
	if err != nil {
		return "", err
	}
	return b.Docker.Freeze(ctx, container, b.Project, append(stored, openimage.AsksChange(asks))...)
}

// Kill removes the container; Stop only ends it.
func (b Images) Kill(ctx context.Context, container string) { b.Docker.Kill(ctx, container) }

func (b Images) Stop(ctx context.Context, container string) error {
	return b.Docker.Halt(ctx, container)
}

// SetApart keeps the container of a refused turn under a name of its own.
func (b Images) SetApart(ctx context.Context, id string) (openimage.Apart, error) {
	return b.Docker.SetApart(ctx, id, b.Project)
}

// List is openimage's one reading of the servers to cut off.
func (b Images) List(ctx context.Context, image string) openimage.Listed {
	return b.Docker.Listed(ctx, image)
}

// Talk and Ask are the container's conversation and the agent's question.
func (b Images) Talk(ctx context.Context, container, more string) (string, error) {
	return b.Docker.Talk(ctx, container, more)
}

func (b Images) Ask(ctx context.Context, container string) (string, error) {
	return b.Docker.Ask(ctx, container)
}

// Repeated is what Underswell's repeat found. Report is its words, for people and the agent; what was decided is
// in the other fields, so that no line that the project prints is taken for one of Underswell's.
type Repeated struct {
	OK            bool
	Report, Image string
	Older         bool   // something older answered where a start was to be proved
	NewFiles      string // "" or the line on new files
	Unproved      string // "" or the line on what is not proved
}

// Rerun is piece B's check: the written commands in a new container, stopped, started and asked again.
func (b Images) Rerun(ctx context.Context, image string, n Network) (Repeated, error) {
	if _, err := b.Docker.Commands(ctx, image); err != nil {
		if errors.Is(err, openimage.ErrReading) || errors.Is(err, openimage.ErrStored) {
			return Repeated{Image: image}, err
		}
		return Repeated{Report: err.Error(), Image: image}, ctx.Err() // no usable file is the agent's to repair
	}
	report, checked, err := b.Docker.Check(ctx, b.Project, image, b.Limits, n.Cut)
	if err != nil {
		return Repeated{Image: image}, err
	}
	return repeated(report, checked), nil
}

func repeated(r openimage.Report, image string) Repeated {
	older := func(o openimage.Outcome) bool { return o.Older }
	return Repeated{OK: r.Runs(), Report: r.String(), Image: image, NewFiles: r.New, Unproved: r.Unproved,
		Older: slices.ContainsFunc(r.Steps, older) || slices.ContainsFunc(r.Again, older)}
}
