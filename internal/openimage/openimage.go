// Package openimage is the image of one project in the open mode: the whole folder at /project of a general base
// image, the commands of /uw/project.json, and the containers that hold them. Root inside, a writable file system
// and the network are what the mode is; nothing here refuses a project.
package openimage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"underswell/images/open"
	"underswell/internal/sandbox"
)

// The labels of a project's image, the tag of the newest one that passed its check, and the folder inside.
const (
	LabelProject = "uw.open.project"
	LabelTime    = "uw.open.time"
	LabelReal    = "uw.open.real"    // the user chose --real-services; inherited by every later image
	LabelChecked = "uw.open.checked" // on the image with a check's report: the image that was checked; else empty
	passedTag    = "passed"
	ProjectDir   = "/project"

	// ResultLine begins the last line of a job that has a result to start: the image follows.
	ResultLine = "result image: "

	// talkFile is the conversation of the user, the agent and Underswell's repeats; askFile is the agent's
	// question to the user.
	talkFile, askFile = "/uw/talk.md", "/uw/ask.txt"
)

// Docker is the client of the daemon that keeps the images: the docker command with Env added to the environment.
type Docker struct {
	Env      []string
	settings []string      // the file's own, for the commands it runs: see with
	Prefix   string        // of every image and container name; "" is uw-open-
	Stamp    func() string // the tag of a frozen image; nil: the time
	Say      func(string)  // hears every step that a check or a start ran; nil: nobody
	Helper   string        // the image with ip that cuts servers off; "": the one Base tags

	Folder string // the project's folder on the host, noted on every image made; "": as the image it comes from

	local   *here  // set by Here: commands run in this container, not by docker exec
	limit   int    // set by most: of each output of a command
	kept    bool   // set for a kept container: a step's port can stand for its ready sign
	refused string // for keepSeen: see Seen.Refused
}

// Limits of a project's container. The zero value takes the defaults.
// Offline starts it without a network; Real marks it, and every image made from it, as --real-services;
// Keep keeps the container after a stop; On marks it, and every image made from it, as a project on that machine.
// Serve makes the tool server of the open mode its main process, on a volume of its own that the model's
// container joins; Command ends every command that Underswell runs (0: 30 minutes).
type Limits struct {
	CPUs, Memory string        // --cpus ("": all of the machine) and --memory ("": 8g)
	Ready        time.Duration // how long a start or a service may take to answer; 0: 10 minutes

	Offline, Real, Keep, Serve bool

	Image  string // the version that Run starts; "": the newest that passed, or else the newest
	On     string // --on USER@HOST[:PORT]
	System string // of that machine, see LabelSystem

	Machine string // the id of its record, see LabelMachine

	Command time.Duration

	run bool // of the running application: its own network
}

func (d Docker) name(rest string) string {
	if d.Prefix == "" {
		return "uw-open-" + rest
	}
	return d.Prefix + rest
}

// A project can put anything where Underswell reads: what one file may hold, and a report, which has the end of
// every command's output.
const oneFile, oneReport = 64 << 10, 4 << 20

var errTooMuch = errors.New("more came than Underswell reads")

// most is d for a command that reads what a project's container wrote: past n bytes it is ended and fails.
func (d Docker) most(n int) Docker {
	d.limit = n
	return d
}

type capped struct {
	to   *bytes.Buffer
	most int
	over func()
}

func (c capped) Write(p []byte) (int, error) {
	if c.to.Len()+len(p) > c.most {
		c.over()
		return 0, errTooMuch
	}
	return c.to.Write(p)
}

// run is one docker command: its standard output, or an error with the command's own last words.
func (d Docker) run(ctx context.Context, stdin io.Reader, args ...string) (string, error) {
	var out, errOut bytes.Buffer
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var over atomic.Bool // the two streams are copied at once
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Env = append(os.Environ(), d.Env...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, &out, &errOut
	if d.limit > 0 {
		end := func() { over.Store(true); cancel() }
		cmd.Stdout, cmd.Stderr = capped{&out, d.limit, end}, capped{&errOut, d.limit, end}
	}
	start := cmd.Run
	if d.local != nil {
		var detach bool
		var err error
		if cmd, detach, err = d.local.command(ctx, args); err != nil {
			return "", err
		}
		if start = cmd.Run; detach {
			start = func() error { return d.local.keep(cmd) }
		} else {
			cmd.Stdout, cmd.Stderr = &out, &errOut
		}
	}
	err := start()
	if over.Load() {
		return "", fmt.Errorf("docker %s: %w", args[0], errTooMuch)
	}
	if err != nil {
		return out.String(), fmt.Errorf("docker %s: %w: %s", args[0], err, strings.TrimSpace(errOut.String()+out.String()))
	}
	return out.String(), nil
}

// Base is the base image with the binaries of the image core, built here when this text and core have none yet.
func (d Docker) Base(ctx context.Context, core string) (string, error) {
	sum := sha256.Sum256([]byte(open.Dockerfile + core))
	tag := d.name("base:" + hex.EncodeToString(sum[:6]))
	_, err := d.run(ctx, nil, "image", "inspect", "--format", "{{.Id}}", tag)
	if err != nil {
		_, err = d.run(ctx, strings.NewReader(open.Dockerfile), "build", "--quiet", "--tag", tag, "--build-arg", "UW_CORE="+core, "-")
	}
	if err == nil {
		err = Retag(func() error { _, err := d.run(ctx, nil, "tag", tag, d.helper()); return err })
	}
	return tag, err
}

// Retag gives a name that every project shares: two that start at once collide in the daemon ("AlreadyExists"), and
// then the name is free again a moment later.
func Retag(tag func() error) error {
	err := tag()
	for i := 0; i < 10 && err != nil && strings.Contains(err.Error(), "AlreadyExists"); i++ {
		time.Sleep(100 * time.Millisecond)
		err = tag()
	}
	return err
}

// Start starts a container of image that stays until Kill: root, writable, on the network, with the ports
// published as ports says (on 127.0.0.1 alone) and env set for every command in it. The servers of cut are cut off from it
// (see Isolate); a container that they could not be cut off from is removed.
func (d Docker) Start(ctx context.Context, image, container string, l Limits, env, cut []string, ports ...string) error {
	_, err := d.create(ctx, image, container, l, env, cut, ports...)
	return err
}

// Create is Start that says which container it made.
func (d Docker) Create(ctx context.Context, image, container string, l Limits, env, cut []string, ports ...string) (string, error) {
	return d.create(ctx, image, container, l, env, cut, ports...)
}

// create is Start, and gives the ID of the new container: what goes on with it acts on that, not on its name,
// which another container may have taken meanwhile.
func (d Docker) create(ctx context.Context, image, container string, l Limits, env, cut []string, ports ...string) (string, error) {
	if l.Memory == "" {
		l.Memory = "8g"
	}
	user := "0:0"
	if l.Serve { // the group is the one the model's bridge has, so that it reaches the socket
		user = "0:" + strconv.Itoa(sandbox.SharedGID)
	}
	args := []string{"run", "--detach", "--init", "--name=" + container, "--label=uw.role=open", "--user=" + user,
		"--memory=" + l.Memory, "--pids-limit=16384"}
	main := []string{image, "-c", mainScript}
	if l.Serve {
		args = append(args, "--volume="+sandbox.SockDir, "--workdir="+ProjectDir, "--env=HOME=/root", "--entrypoint=uw-toolserver")
		main = []string{image, "serve", sandbox.SockPath, "--open"}
	} else {
		args = append(args, "--entrypoint=sh", "--stop-timeout="+stopSeconds)
	}
	if l.CPUs != "" {
		args = append(args, "--cpus="+l.CPUs)
	}
	if !l.Keep {
		args = append(args, "--rm")
	}
	if l.Real {
		args = append(args, "--label="+LabelReal+"=true")
	}
	if l.Offline {
		ports, cut = nil, nil
	}
	args = append(args, NetArgs(cut, l.Offline)...)
	call := ""
	if l.run { // an application's container: what this call made is found by this, also when the start failed
		call = "uw.open.call=" + strconv.FormatInt(time.Now().UnixNano(), 36)
		args = append(args, "--label="+call)
		if len(cut) > 0 {
			entries, _ := json.Marshal(cut)
			args = append(args, "--label="+LabelCut+"="+string(entries))
		}
	} else if stored, err := cutList(cut); err != nil {
		return "", err
	} else if stored != "" {
		// The image made of this container holds them, also the one that Recover makes; no password of an entry.
		args = append(args, "--label="+LabelCut+"="+stored)
	}
	on, project, err := d.onImage(ctx, image)
	if err != nil {
		return "", err
	}
	if on != "" {
		args = append(args, "--volume="+d.onVolume(project)+":"+onDir+":ro")
	}
	if project != "" && !l.Offline { // the base image, which has no project, only copies one in
		if l.run {
			project += runNet
		}
		network, err := d.projectNetwork(ctx, project)
		if err != nil {
			return "", err
		}
		args = append(args, network)
	}
	if l.On != "" {
		args = append(args, "--label="+LabelOn+"="+l.On)
	}
	if l.System != "" {
		args = append(args, "--label="+LabelSystem+"="+l.System)
	}
	if l.Machine != "" {
		args = append(args, "--label="+LabelMachine+"="+l.Machine)
	}
	for _, e := range env {
		args = append(args, "--env="+e)
	}
	for _, p := range ports {
		args = append(args, "--publish="+p)
	}
	out, err := d.run(ctx, nil, append(args, main...)...)
	if err != nil {
		if call != "" {
			after, cancel := cleanup(ctx)
			defer cancel()
			made, _ := d.run(after, nil, "ps", "--all", "--quiet", "--no-trunc", "--filter", "label="+call)
			for _, id := range strings.Fields(made) {
				d.Kill(after, id)
			}
		}
		if project != "" && !l.Offline { // the network made for it, when nothing else is on it
			after, cancel := cleanup(ctx)
			defer cancel()
			DropNetwork(after, d.Output, d.NetworkName(project))
		}
		return "", err
	}
	id := strings.TrimSpace(out)
	if id == "" {
		id = container
	}
	if err := d.Isolate(ctx, id, cut); err != nil {
		after, cancel := cleanup(ctx)
		defer cancel()
		d.Kill(after, id)
		return "", err
	}
	return id, nil
}

// cleanup is for what is removed after ctx has ended too: a daemon that does not answer holds nobody longer.
func cleanup(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
}

// Kill removes a container, if it is there.
func (d Docker) Kill(ctx context.Context, container string) {
	d.Remove(ctx, container)
}

// Halt ends a container and keeps it. It returns nil only when the daemon says that nothing runs in it.
func (d Docker) Halt(ctx context.Context, container string) error {
	_, stopped := d.run(ctx, nil, "stop", "--time=10", container)
	running, err := d.run(ctx, nil, "inspect", "--format", "{{.State.Running}}", container)
	if err == nil && strings.TrimSpace(running) == "false" {
		return nil
	}
	return fmt.Errorf("the container %s could not be stopped: %w", container, errors.Join(stopped, err, errors.New("it is not known to have stopped")))
}

// Recover keeps what an earlier job left in the container as the project's next image, and only then removes
// the container. agents are the containers of that job's agent, which are removed first; the container is then
// stopped, so that nothing writes in it while it is kept. It returns that image, "" when there is no such container.
func (d Docker) Recover(ctx context.Context, container, project string, agents ...string) (string, error) {
	id, err := Container(ctx, d.Output, container)
	if err != nil {
		return "", fmt.Errorf("looking for the work of an earlier job: %w", err)
	}
	if id == "" {
		return "", nil
	}
	for _, agent := range agents {
		// An older client fails for one that is not there.
		if _, err := d.run(ctx, nil, "rm", "--force", agent); err != nil && !strings.Contains(err.Error(), "No such container") {
			return "", fmt.Errorf("the agent of an earlier job could not be removed: %w; the container %s stays as it is", err, container)
		}
	}
	if err := d.Halt(ctx, id); err != nil {
		return "", fmt.Errorf("the container %s of an earlier job holds work that no image has: %w; it stays as it is", container, err)
	}
	// Nobody took its question: an answer that its container carries from an earlier image is not this one's.
	image, err := d.commit(ctx, id, project, "", AsksChange(""))
	if err != nil {
		return "", fmt.Errorf("the container %s of an earlier job holds work that no image has, and it could not be kept: %w; it stays as it is: free what the error names, then: underswell project open %s (to give that work up: docker rm --force %s)",
			container, err, project, container)
	}
	d.Kill(ctx, id)
	return image, nil
}

// Talk adds more to the container's conversation and returns its end: more than a prompt takes, so that whoever
// makes one sees that something is left out.
func (d Docker) Talk(ctx context.Context, container, more string) (string, error) {
	script := "umask 0; cat >>" + talkFile + " && tail -c 32768 " + talkFile
	if more != "" { // the first who writes an entry says first from where on the file has this form
		script = "umask 0; " + markScript + " && cat >>" + talkFile + " && tail -c 32768 " + talkFile
	}
	return d.run(ctx, strings.NewReader(more), "exec", "--interactive", "--user=0:0", container, "sh", "-c", script)
}

// Known limit: a job cut between the question's append and the removal of its file may append it again.

// Ask moves the agent's question into the container's conversation, in one step, and returns it, "" when there
// is none. A question that cannot be read or written there stays where it is.
func (d Docker) Ask(ctx context.Context, container string) (string, error) {
	out, err := d.run(ctx, nil, "exec", "--user=0:0", container, "sh", "-c",
		"if [ -e "+askFile+" ]; then umask 0; q=$(cat "+askFile+") && { [ -z \"$q\" ] || { "+markScript+" && printf '%s\\n' \"$q\" | sed -e '1s/^/"+TheAgentAsks+": /' -e '2,$s/^/  /' >>"+talkFile+
			"; }; } && rm -f "+askFile+" && printf %s \"$q\"; fi")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// readTalk is the shell command that gives the conversation: none yet is empty, any other failure is one.
const readTalk = "if [ -e " + talkFile + " ]; then cat " + talkFile + "; fi"

// Freeze commits the running container as the project's next image and returns its digest. The result of an
// earlier check does not go along: a file that cannot be removed fails the freeze.
func (d Docker) Freeze(ctx context.Context, container, project string, changes ...string) (string, error) {
	if _, err := d.run(ctx, nil, "exec", "--user=0:0", container, "rm", "-rf", checkFile); err != nil {
		return "", err
	}
	return d.commit(ctx, container, project, "", changes...)
}

func (d Docker) commit(ctx context.Context, container, project, checked string, changes ...string) (string, error) {
	now := time.Now().UTC()
	tag := now.Format("20060102T150405.000000000")
	if d.Stamp != nil {
		tag = d.Stamp()
	}
	args := []string{"commit", "--change", "LABEL " + LabelProject + "=" + project, "--change", "LABEL " + LabelTime + "=" + now.Format(time.RFC3339Nano),
		"--change", "LABEL " + LabelChecked + `="` + checked + `"`, "--change", "LABEL " + LabelSame + `=""`, "--change", "ENTRYPOINT []", "--change", `CMD ["sleep","infinity"]`}
	if d.Folder != "" {
		args = append(args, "--change", "LABEL "+LabelFolder+`="`+base64.StdEncoding.EncodeToString([]byte(d.Folder))+`"`)
	}
	for _, c := range changes { // a later label of the same name wins
		args = append(args, "--change", c)
	}
	out, err := d.run(ctx, nil, append(args, container, d.name(project+":"+tag))...)
	return strings.TrimSpace(out), err
}

// MarkPassed records that image passed Underswell's own check: it is then the project's image, unless a newer one
// is that already. Another may be marked between that reading and the tag.
func (d Docker) MarkPassed(ctx context.Context, project, image string) error {
	all, err := d.images(ctx, project)
	if err != nil {
		return err
	}
	var holder, mine time.Time
	for _, i := range all { // oldest first
		if i.Passed {
			holder = parsed(i.Time)
		}
		if i.ID == image {
			mine = parsed(i.Time)
		}
	}
	if !mine.IsZero() && holder.After(mine) {
		return nil
	}
	_, err = d.run(ctx, nil, "tag", image, d.name(project+":"+passedTag))
	return err
}

// Image is one project image of the daemon. Checked is the image that its report is of.
type Image struct {
	ID, Project, Time, Checked string
	Passed, Real               bool
	On                         string // user@host[:port] of --on
	System                     string // see LabelSystem
	Machine                    string // see LabelMachine
	Same                       string // see LabelSame
	Asks                       string // see LabelAsks
}

// ListArgs are the docker arguments that list the ids of the project images, of every project when project is "".
func ListArgs(project string) []string {
	label := LabelProject
	if project != "" {
		label += "=" + project
	}
	return []string{"image", "ls", "--quiet", "--no-trunc", "--filter", "label=" + label}
}

// InspectArgs are the docker arguments whose output ParseImages reads.
func InspectArgs(ids []string) []string {
	return append([]string{"image", "inspect", "--format", `{{.Id}} {{index .Config.Labels "` + LabelProject + `"}} {{index .Config.Labels "` + LabelTime + `"}} real={{with index .Config.Labels "` + LabelReal + `"}}{{.}}{{end}} checked={{with index .Config.Labels "` + LabelChecked + `"}}{{.}}{{end}} on={{with index .Config.Labels "` + LabelOn + `"}}{{.}}{{end}} system={{with index .Config.Labels "` + LabelSystem + `"}}{{.}}{{end}} same={{with index .Config.Labels "` + LabelSame + `"}}{{.}}{{end}} machine={{with index .Config.Labels "` + LabelMachine + `"}}{{.}}{{end}} asks={{with index .Config.Labels "` + LabelAsks + `"}}{{.}}{{end}} {{join .RepoTags " "}}`}, ids...)
}

// ParseImages reads the output of InspectArgs, oldest first. Passed is the project's own tag and no other.
func (d Docker) ParseImages(out string) []Image {
	var images []Image
	for _, line := range strings.Split(out, "\n") {
		if f := strings.Fields(line); len(f) >= 3 {
			image := Image{ID: f[0], Project: f[1], Time: f[2],
				Passed: slices.Contains(f[3:], d.name(f[1]+":"+passedTag)), Real: slices.Contains(f[3:], "real=true")}
			for _, field := range f[3:] {
				if checked, found := strings.CutPrefix(field, "checked="); found {
					image.Checked = checked
				}
				if on, found := strings.CutPrefix(field, "on="); found {
					image.On = on
				}
				if same, found := strings.CutPrefix(field, "same="); found {
					image.Same = same
				}
				if machine, found := strings.CutPrefix(field, "machine="); found {
					image.Machine = machine
				}
				if asks, found := strings.CutPrefix(field, "asks="); found {
					image.Asks = asks
				}
				if system, found := strings.CutPrefix(field, "system="); found {
					image.System = system
				}
			}
			images = append(images, image)
		}
	}
	slices.SortStableFunc(images, func(a, b Image) int { return parsed(a.Time).Compare(parsed(b.Time)) })
	return images
}

func parsed(stamp string) time.Time {
	t, _ := time.Parse(time.RFC3339Nano, stamp)
	return t
}

// Keep are the images gc never removes: each project's newest one, its newest one that passed and every one
// newer than that. images are oldest first, as ParseImages gives them.
func Keep(images []Image) map[string]bool {
	newest := map[string]string{}
	passed := map[string]bool{}
	keep := map[string]bool{}
	for _, i := range images {
		newest[i.Project] = i.ID
		passed[i.Project] = passed[i.Project] || i.Passed
		if passed[i.Project] {
			keep[i.ID] = true
		}
	}
	for _, id := range newest {
		keep[id] = true
	}
	return keep
}

// Newest is the project's image: the newest that passed its check, or else the newest, and passed says which.
func (d Docker) Newest(ctx context.Context, project string) (image Image, err error) {
	all, err := d.images(ctx, project)
	return newest(all), err
}

func newest(all []Image) (image Image) {
	for _, i := range all {
		if i.Passed || !image.Passed {
			image = i
		}
	}
	return image
}

// Latest is the project's newest image, passed or not: the one that work on the project goes on from.
func (d Docker) Latest(ctx context.Context, project string) (Image, error) {
	all, err := d.images(ctx, project)
	if err != nil {
		return Image{}, err
	}
	return all[len(all)-1], nil
}

// images are the project's, oldest first, and at least one.
func (d Docker) images(ctx context.Context, project string) (all []Image, err error) {
	out, err := d.run(ctx, nil, ListArgs(project)...)
	if err != nil {
		return nil, err
	}
	if ids := strings.Fields(out); len(ids) > 0 {
		if out, err = d.describe(ctx, ids); err != nil {
			return nil, err
		}
		all = d.ParseImages(out)
	}
	if len(all) == 0 {
		return nil, errors.New("there is no image of " + project + ": run underswell project add --open FOLDER")
	}
	return all, nil
}
