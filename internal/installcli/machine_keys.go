package installcli

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"underswell/internal/machines"
	"underswell/internal/openimage"
)

// keysOfThisRun is asked before the project's key volume is filled. The drop that it gives removes the volume if
// this run made it, no image of the project was published and it holds nothing but what KeepKey writes; a volume that
// was there before is never removed. The look into it (with image) and the removal are two steps: what is written
// into the volume, or a volume of this name that is put there, between the two is removed with it.
func keysOfThisRun(ctx context.Context, std IO, env Env, d openimage.Docker, image, name string) (drop func(), err error) {
	volume := d.KeyVolume(name)
	present, err := keysThere(ctx, env, d, name)
	if err != nil {
		return nil, err
	}
	if present {
		return func() {}, nil
	}
	if _, err := must(ctx, env.Runner, "create the volume "+volume, docker("volume", "create", "--label="+openimage.LabelProject+"="+name, volume)); err != nil {
		return nil, err
	}
	return func() {
		after, cancel := context.WithTimeout(context.WithoutCancel(ctx), readLimit)
		defer cancel()
		images, err := openImagesOf(after, env, name)
		if err == nil && len(images) == 0 {
			other, look := d.ForeignEntry(after, image, name)
			switch {
			case look != nil:
				fmt.Fprintf(std.Stdout, "note: the volume %s is left: what it holds, maybe copies of the key, could not be read: %q\n", volume, look.Error())
			case other != "":
				fmt.Fprintf(std.Stdout, "note: the volume %s is left: it holds %q, which was not put there with the key\n", volume, other)
			default:
				_, err = must(after, env.Runner, "remove the key volume", docker("volume", "rm", volume))
			}
		}
		if err != nil {
			fmt.Fprintf(std.Stdout, "note: the volume %s, with copies of the key, may be left: %v\n", volume, err)
		}
	}, nil
}

// keysThere says whether the project's key volume is there; one that is not ours is an error.
func keysThere(ctx context.Context, env Env, d openimage.Docker, name string) (bool, error) {
	volume := d.KeyVolume(name)
	res, err := env.Runner.Run(ctx, docker("volume", "inspect", "--format", "{{.Name}}", volume))
	if err != nil {
		return false, err
	}
	present, err := inspectPresence("volume", volume, res)
	if err != nil || !present {
		return false, err
	}
	return true, ownKeys(ctx, env, volume, name)
}

// ownKeys: an earlier release gave no label; for such a volume an image on a machine shows that it is ours.
func ownKeys(ctx context.Context, env Env, volume, name string) error {
	other := openimage.Volume(ctx, openDaemon(env), volume, openimage.LabelProject, name)
	var no *openimage.Refused
	if !errors.As(other, &no) || !no.Unlabelled {
		return other
	}
	images, err := openImagesOf(ctx, env, name)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(images, func(i openimage.Image) bool { return i.On != "" }) {
		return nil
	}
	return other
}

// withoutRemoved is the last look at the record before the first image of a project. A machine that was removed
// while it was added leaves the change that gives the project its address and user alone, as one of the long form;
// a key that is not the one of the preparation publishes nothing.
func withoutRemoved(ctx context.Context, env Env, machine, keyPrint string) ([]string, error) {
	if machine == "" {
		return nil, nil
	}
	list, err := machineRecords(ctx, env)
	if err != nil && !errors.Is(err, errNoMachines) {
		return nil, err
	}
	i := slices.IndexFunc(list, func(m machines.Machine) bool { return m.ID == machine })
	if i < 0 {
		return []string{openimage.NoMachine}, nil
	}
	if list[i].KeyPrint != keyPrint {
		return nil, errors.New("the key of the machine changed meanwhile, add the project again")
	}
	return nil, nil
}

// publish freezes the first image of a project. With a machine by name the last look at its record and the commit
// are made under the machines' lock, so no removal comes between them; gone says that the machine was removed before.
func publish(ctx context.Context, env Env, d openimage.Docker, container, name, machine, keyPrint string) (image string, gone bool, err error) {
	if machine != "" {
		release, err := d.Hold(ctx, env.Images.App)
		if err != nil {
			return "", false, err
		}
		defer release()
	}
	changes, err := withoutRemoved(ctx, env, machine, keyPrint)
	if err != nil {
		return "", false, err
	}
	image, err = d.Freeze(ctx, container, name, changes...)
	return image, len(changes) > 0, err
}
