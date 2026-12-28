package installcli

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"underswell/internal/openimage"
)

var openNameRun = regexp.MustCompile("[^a-z0-9]+")

// openName is the name of an open project's images and containers: any folder's name can be made into one.
func openName(name string) string {
	if n := strings.Trim(openNameRun.ReplaceAllString(strings.ToLower(name), "-"), "-"); n != "" {
		return n
	}
	return "project"
}

// openDocker is the client of the same daemon that the other commands use, and the installation's limits.
func openDocker(env Env) (openimage.Docker, openimage.Limits) {
	d := openimage.Docker{Prefix: env.OpenPrefix}
	if r, ok := env.Runner.(ExecRunner); ok {
		d.Env = r.Env
	}
	var l openimage.Limits
	for _, pair := range strings.Split(env.Images.Limits, ",") {
		switch k, v, _ := strings.Cut(pair, "="); k {
		case "cpus":
			l.CPUs = v
		case "memory":
			l.Memory = v
		}
	}
	return d, l
}

// openBase is the base image of the installation's core image, built when the machine has none yet.
func openBase(ctx context.Context, env Env, d openimage.Docker) (string, error) {
	core := env.Images.Core
	if err := ensureImage(ctx, env, core); err != nil {
		return "", err
	}
	if strings.Contains(core, "@") {
		local, _ := localBase(core)
		if err := openimage.Retag(func() error {
			_, err := must(ctx, env.Runner, "name the core image on this machine", docker("tag", core, local))
			return err
		}); err != nil {
			return "", err
		}
		core = local
	}
	return d.Base(ctx, core)
}

// projectAddOpen is underswell project add --open [--real-services] [NAME] FOLDER: the folder as it is goes into the project's
// image, and the job that gets it running is started and followed.
func projectAddOpen(ctx context.Context, std IO, env Env, c Command) (failed error) {
	folder, err := filepath.Abs(c.Folder)
	if err != nil {
		return err
	}
	name := c.Project
	if name == "" {
		name = filepath.Base(folder)
	}
	name = openName(name)
	var key, knownHosts []byte
	byName := c.On != "" && !strings.Contains(c.On, "@")
	if c.On != "" && !byName { // before anything changes
		if key, err = os.ReadFile(c.Key); err != nil {
			return err
		}
		if knownHosts, err = os.ReadFile(c.KnownHosts); err != nil {
			return err
		}
	}
	if err := requireDaemon(ctx, env); err != nil {
		return err
	}
	var machine, keyPrint string // the id and the key print of the record, of --on NAME
	if byName {
		m, read, err := machineByName(ctx, env, c.On)
		if err != nil {
			return err
		}
		machine, keyPrint, c.On, key, knownHosts = m.ID, m.KeyPrint, m.Address, read, []byte(m.HostKey+"\n")
	}
	added, err := openAdding(env, name)
	if err != nil {
		return err
	}
	defer added()
	if state, _, err := openJobState(ctx, env, openJobName(env, name)); err != nil {
		return err
	} else if strings.HasPrefix(state, "running ") {
		return fmt.Errorf("%s is being got running; nothing was changed; wait for it, or first: underswell project stop %s", name, name)
	}
	// An image of this name would hide the closed project from "project open".
	if closed, err := closedName(env, name); err != nil {
		return err
	} else if closed {
		return fmt.Errorf("%s is a closed project of this installation; nothing was changed; use another name: underswell project add --open NAME %s", name, folder)
	}
	had, err := openImagesOf(ctx, env, name)
	if err != nil {
		return err
	}
	// A project of a machine is renewed by that machine alone.
	if i := slices.IndexFunc(had, func(i openimage.Image) bool { return i.Machine != "" && i.Machine != machine }); i >= 0 {
		return fmt.Errorf("This project belongs to the machine %s; nothing was changed", machineCalled(ctx, env, had[i].Machine, had[i].On))
	}
	if i := slices.IndexFunc(had, func(i openimage.Image) bool { return i.On != c.On }); i >= 0 {
		on := "without --on"
		if had[i].On != "" {
			on = "with --on " + had[i].On
		}
		return fmt.Errorf("the name %s is a project %s; nothing was changed; use another name: underswell project add --open NAME %s", name, on, folder)
	}
	if len(had) > 0 { // the images say whose project this is, also when this command has no record of it
		if err := openSameFolder(ctx, env, name, folder, had[len(had)-1].ID); err != nil {
			return err
		}
	}
	d, limits := openDocker(env)
	// Asked before the first effect: a refusal leaves no record, no key, no repository and no stored words.
	job := openJobName(env, name)
	boxes := []string{job, openBox(d, "git", name)}
	if len(had) == 0 {
		boxes = append(boxes, openBox(d, "add", name))
	}
	if err := openimage.Free(ctx, openDaemon(env), job, boxes...); err != nil {
		return err
	}
	if c.On != "" {
		if _, err := keysThere(ctx, env, d, name); err != nil {
			return err
		}
	}
	if err := openRemember(env, name, folder); err != nil {
		return err
	}
	// A refusal from here on comes after that record: it says so, unless the following said what stays.
	defer func() { failed = openimage.Stays(failed, "the name "+name+" stays recorded for this folder") }()
	limits.Real, limits.Offline = c.Real, true // nothing runs while the folder is copied
	// The name is free for another add only when the job is there to be seen.
	follow := func() error {
		wizard := env.unlockWizard
		env.unlockWizard = func() {
			added()
			if wizard != nil {
				wizard()
			}
		}
		return openTalk(ctx, std, env, name, openFollow(ctx, std, env, name, true, ""))
	}
	// The project is there, and what the agent did is in its images only: the folder is not brought again.
	if len(had) > 0 {
		line := name + " is a project of this folder already: going on with it, the folder is not brought again"
		if c.Real && !had[len(had)-1].Real {
			line += " and --real-services is not set on it"
		}
		fmt.Fprintln(std.Stdout, line+" (for a project from the folder as it is now: underswell project add --open NAME "+folder+")")
		if c.On != "" { // the key may be a new one
			base, err := openBase(ctx, env, d)
			if err != nil {
				return err
			}
			if _, err := keysOfThisRun(ctx, std, env, d, base, name); err != nil {
				return err
			}
			if machine != "" && had[len(had)-1].Machine == "" {
				removal := "and removing the machine does not wait for it"
				if slices.ContainsFunc(had, func(i openimage.Image) bool { return i.Machine == machine }) {
					removal = "but an older image of it names this machine, so removing the machine still waits for it"
				}
				fmt.Fprintf(std.Stdout, "note: the newest image of %s records no machine, so the Machines page does not list it at this machine, %s\n", name, removal)
			}
			if err := d.KeepKey(ctx, base, name, c.On, key, knownHosts); err != nil {
				return err
			}
		}
		return follow()
	}
	if c.Real {
		fmt.Fprintln(std.Stdout, "note: every server that the project's own files name can be reached; what agents do there is real")
	} else {
		fmt.Fprintln(std.Stdout, "note: the outside servers that the project's settings name are cut off from its containers; keys in its files are used")
		fmt.Fprintln(std.Stdout, "a server found once stays cut off for this project's later versions, until the project is added anew from its folder")
	}
	base, err := openBase(ctx, env, d)
	if err != nil {
		return err
	}
	published := false
	if c.On != "" {
		drop, err := keysOfThisRun(ctx, std, env, d, base, name)
		if err != nil {
			return err
		}
		defer func() { // after the containers that use it are gone
			if !published {
				drop()
			}
		}()
		if err := d.KeepKey(ctx, base, name, c.On, key, knownHosts); err != nil {
			return err
		}
		limits.On, limits.Machine = c.On, machine
		if limits.System, err = d.System(ctx, base, name); err != nil {
			return fmt.Errorf("%s did not answer by ssh; the project was not added: %w", c.On, err)
		}
		fmt.Fprintf(std.Stdout, "note: the project's commands run on %s by ssh with your key; outside servers are NOT cut off on that machine\n", c.On)
	}
	container := openBox(d, "add", name)
	if err := d.Clear(ctx, container); err != nil {
		return err
	}
	if err := d.Start(ctx, base, container, limits, nil, nil); err != nil {
		return err
	}
	defer d.Kill(context.WithoutCancel(ctx), container)
	left, err := d.Bring(ctx, container, folder)
	for _, line := range left {
		fmt.Fprintln(std.Stdout, "not brought:", line)
	}
	if err != nil {
		return err
	}
	if rec, found, err := loadOpenRecord(env, name); err == nil && found {
		d.Folder = rec.Folder
	}
	if err := d.Remember(ctx, container); err != nil {
		fmt.Fprintln(std.Stdout, "note: the folder's Git could not be read in the image:", err)
	}
	image, gone, err := publish(ctx, env, d, container, name, machine, keyPrint)
	if err != nil {
		return err
	}
	published = true
	fmt.Fprintln(std.Stdout, "added:", name, image)
	if gone {
		fmt.Fprintf(std.Stdout, "note: the machine at %s was removed while the project was being added, so the project records no machine and the Machines page will not list it\n", c.On)
	}
	return follow()
}

// openBox is the name of the container in which "project add" does the work of kind.
func openBox(d openimage.Docker, kind, name string) string {
	if d.Prefix == "" {
		return "uw-open-" + kind + "-" + name
	}
	return d.Prefix + kind + "-" + name
}

// openSameFolder refuses folder for the project whose image names another one.
func openSameFolder(ctx context.Context, env Env, name, folder, image string) error {
	res, err := must(ctx, env.Runner, "read which folder the project's image is of", docker("image", "inspect", "--format",
		`{{with index .Config.Labels "`+openimage.LabelFolder+`"}}{{.}}{{end}}`, image))
	if err != nil {
		return err
	}
	named, err := base64.StdEncoding.DecodeString(strings.TrimSpace(res.Stdout))
	if err != nil {
		return fmt.Errorf("the folder that the project's image names cannot be read: %w", err)
	}
	if len(named) == 0 { // an image from before the folder was noted
		return nil
	}
	resolved, err := resolveFolder(env, folder)
	if err != nil {
		return err
	}
	if resolved != string(named) {
		return fmt.Errorf("the name %s is the project of %s; nothing was changed; give another name: underswell project add --open NAME %s", name, named, folder)
	}
	return nil
}

// openImagesOf are one project's images, oldest first, none when it has none yet.
func openImagesOf(ctx context.Context, env Env, name string) ([]openimage.Image, error) {
	res, err := must(ctx, env.Runner, "list the project's images", docker(openimage.ListArgs(name)...))
	ids := strings.Fields(res.Stdout)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	if res, err = must(ctx, env.Runner, "read the project's images", docker(openimage.InspectArgs(ids)...)); err != nil {
		return nil, err
	}
	d, _ := openDocker(env)
	return d.ParseImages(res.Stdout), nil
}

// projectRun is underswell project run, stop, open, status and say NAME.
func projectRun(ctx context.Context, std IO, env Env, c Command) error {
	if err := requireDaemon(ctx, env); err != nil {
		return err
	}
	name := openName(c.Project)
	switch c.Name {
	case "project status":
		return openFollow(ctx, std, env, name, false, "")
	case "project stop":
		return openStop(ctx, std, env, name)
	case "project run":
		return openTalk(ctx, std, env, name, openStart(ctx, std, env, name, "", c.Flag))
	}
	return openTalk(ctx, std, env, name, openFollow(ctx, std, env, name, true, c.Value))
}

// openStart runs a project's version and shows its screen; image "" is the one that project run takes.
func openStart(ctx context.Context, std IO, env Env, name, image string, flag ...string) error {
	d, limits := openDocker(env)
	limits.Image = image
	if _, err := openBase(ctx, env, d); err != nil { // the helper that cuts servers off
		return err
	}
	run := d.Run
	switch strings.Join(flag, "") {
	case "--clean-data":
		run = d.Clean
	case "--before":
		run = d.Before
	}
	r, err := run(ctx, name, limits, nil)
	if err != nil {
		if _, none := d.Latest(ctx, name); none != nil {
			return err
		}
		return startFailed{err}
	}
	openScreen(std.Stdout, name, r)
	for _, note := range r.Notes {
		fmt.Fprintln(std.Stdout, note)
	}
	return nil
}

// startFailed is a project that is there and could not be started: the user can still answer that.
type startFailed struct{ error }

// goesOn says whether the project is there after err, so that what the user says still reaches the agent.
func goesOn(err error) bool {
	return errors.As(err, new(startFailed)) || errors.As(err, new(notRegistered))
}

func sayFailed(std IO, err error) {
	if errors.As(err, new(startFailed)) {
		fmt.Fprintln(std.Stdout, "it could not be started:", err)
		return
	}
	fmt.Fprintln(std.Stdout, err)
}

// openTalk goes on with the conversation on a terminal: what the user types starts the next job, until an empty
// line or the end of the input. err is that of what came before.
func openTalk(ctx context.Context, std IO, env Env, name string, err error) error {
	told := false
	for ctx.Err() == nil && typing(env) {
		if err != nil {
			if !goesOn(err) {
				break
			}
			sayFailed(std, err)
		}
		if !told {
			told = true
			fmt.Fprintln(std.Stdout, "The agent of "+name+" reads what you type here; Enter on an empty line leaves.")
		}
		fmt.Fprint(std.Stdout, "> ")
		words := env.Line(ctx)
		for first := strings.Fields(words); len(first) > 0 && first[0] == "underswell"; first = strings.Fields(words) {
			fmt.Fprint(std.Stdout, "That is a command for the terminal, not for the agent: leave with Enter on an empty line first."+newline+"> ")
			words = env.Line(ctx)
		}
		if words == "" {
			break
		}
		err = openFollow(ctx, std, env, name, true, words)
	}
	return err
}

// typing says whether there is a user who can be asked for a line.
func typing(env Env) bool { return env.Line != nil && env.Terminal != nil && env.Terminal() }

// openImages adds the project images to what gc looks at, and protects the ones that are each project's.
func openImages(ctx context.Context, env Env, in *GCInput) error {
	res, err := must(ctx, env.Runner, "list the project images", imageListCmd(openimage.LabelProject))
	if err != nil {
		return err
	}
	rows, err := parseImageRows(res.Stdout)
	if err != nil || len(rows) == 0 {
		return err
	}
	ids := make([]string, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	if res, err = must(ctx, env.Runner, "read the project images", docker(openimage.InspectArgs(ids)...)); err != nil {
		return err
	}
	d, _ := openDocker(env)
	images := d.ParseImages(res.Stdout)
	theirs, err := gcTags(ctx, env, in, ids)
	if err != nil {
		return err
	}
	// Another's image is not the project's newest; one of ours with a second name of another still counts.
	for id := range openimage.Keep(slices.DeleteFunc(slices.Clone(images), func(i openimage.Image) bool { return theirs[i.ID] })) {
		in.Protected[id] = true
	}
	for _, row := range rows {
		if slices.ContainsFunc(images, func(i openimage.Image) bool { return i.ID == row.ID }) {
			in.Images = append(in.Images, row)
		}
	}
	return nil
}
