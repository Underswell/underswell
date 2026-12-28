package openimage

// The running application's container is kept: a stop ends it, a start starts the same one again, with what the
// user typed. app-NAME is the application, before-NAME the former version (one at most), next-NAME the one being
// tried, swap-NAME the one that --before moves; old-TIME-NAME are earlier versions that hold what the user typed;
// run-NAME is what an earlier release started. No image is ever made from any of them.

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// LabelSame is on an image that is the same version of the application as the image that it names.
const LabelSame = "uw.open.same"

// runNet ends the name of the running application's own network ("_" cannot be in a project's name): the agent's
// turn, the check and the tasks' containers are not on it.
const runNet = "_run"

// mainScript is the main process of a container that runs no tool server: a stop passes TERM to every process and
// waits up to 20 s, so that a database writes down what it holds.
const mainScript = `trap 'kill -TERM -1; i=0; while [ $i -lt 200 ] && kill -0 -1 2>/dev/null; do sleep 0.1; i=$((i+1)); done; exit 0' TERM
sleep infinity & wait`

// stopSeconds is how long the daemon gives that before it kills.
const stopSeconds = "30"

// keptWait is how long a kept application's own ready sign is waited for before its port is enough.
var keptWait = time.Minute

// FreezeSame is Freeze of a container of the image of, changed in nothing that the application is.
func (d Docker) FreezeSame(ctx context.Context, container, project string, of Image) (string, error) {
	if _, err := d.run(ctx, nil, "exec", "--user=0:0", container, "rm", "-rf", checkFile); err != nil {
		return "", err
	}
	return d.commit(ctx, container, project, "", of.same())
}

// same is the change of a commit that makes an image of the same version of the application as i.
func (i Image) same() string { return "LABEL " + LabelSame + `="` + cmp.Or(i.Same, i.ID) + `"` }

// sameAs is that of the image with this ID: what a check keeps and records is no new version.
func (d Docker) sameAs(ctx context.Context, id string) (string, error) {
	out, err := d.run(ctx, nil, "image", "inspect", "--format", `{{with index .Config.Labels "`+LabelSame+`"}}{{.}}{{end}}`, id)
	return Image{ID: id, Same: strings.TrimSpace(out)}.same(), err
}

// sameVersion: a container of the image id holds the application of wanted.
func sameVersion(all []Image, id string, wanted Image) bool {
	root := func(i Image) string { return cmp.Or(i.Same, i.ID) }
	at := slices.IndexFunc(all, func(i Image) bool { return i.ID == id })
	return id == wanted.ID || id == wanted.Same || (at >= 0 && root(all[at]) == root(wanted))
}

// mine are the docker arguments that leave only containers that Underswell made for this project.
func mine(project string) []string {
	return []string{"--filter", "label=uw.role=open", "--filter", "label=" + LabelProject + "=" + project}
}

// apps are the project's application containers by what their names begin with: app, before, next, swap, run. A
// container of such a name that Underswell did not make for this project ends everything: it is not touched.
func (d Docker) apps(ctx context.Context, project string) (map[string]string, error) {
	out, err := d.run(ctx, nil, "ps", "--all", "--no-trunc", "--format", `{{.ID}} {{.Names}} {{.Label "uw.role"}} {{.Label "`+LabelProject+`"}}`,
		"--filter", "name=^/"+d.name("(app|before|next|swap|run)-"+project)+"$")
	if err != nil {
		return nil, fmt.Errorf("look for the application's containers: %w", err)
	}
	have := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if len(f) != 4 || f[2] != "open" || f[3] != project {
			return nil, fmt.Errorf("there is a container with a name of %s that Underswell did not make for it (%s): nothing is changed", project, line)
		}
		role, _, _ := strings.Cut(strings.TrimPrefix(f[1], d.name("")), "-")
		have[role] = f[0]
	}
	return have, nil
}

// keptIDs are the project's application containers whose names begin with one of roles.
func (d Docker) keptIDs(ctx context.Context, project, roles string) ([]string, error) {
	args := append([]string{"ps", "--all", "--quiet", "--no-trunc", "--filter", "name=^/" + d.name("("+roles+")-"+project) + "$"}, mine(project)...)
	out, err := d.run(ctx, nil, args...)
	return strings.Fields(out), err
}

const oldRole = "old-[0-9T.]+"

// keptNote says how many earlier containers are kept, "" when there are none.
func (d Docker) keptNote(ctx context.Context, project, on string) string {
	ids, err := d.keptIDs(ctx, project, "before|"+oldRole)
	if err != nil || len(ids) == 0 {
		return ""
	}
	size := "size not known"
	if out, err := d.run(ctx, nil, append([]string{"inspect", "--size", "--format", "{{.SizeRw}}"}, ids...)...); err == nil {
		total := 0
		for _, f := range strings.Fields(out) {
			n, _ := strconv.Atoi(f)
			total += n
		}
		size = strconv.Itoa((total+999999)/1000000) + " MB"
	}
	if on != "" { // --clean-data does nothing for a project whose data is on another machine
		return fmt.Sprintf("earlier containers kept: %d (%s)", len(ids), size)
	}
	return fmt.Sprintf("earlier containers kept: %d (%s); this removes them and what is in the application: underswell project run %s --clean-data", len(ids), size, project)
}

func underWay(project string, err error) error {
	if NameTaken(err) {
		return fmt.Errorf("another start of %s is under way; nothing was removed: %w", project, err)
	}
	return err
}

// setAside keeps a container under a name of its own.
func (d Docker) setAside(ctx context.Context, id, project string) error {
	stamp := time.Now().UTC().Format("20060102T150405.000000000")
	if d.Stamp != nil {
		stamp = d.Stamp()
	}
	return d.rename(ctx, id, "old-"+stamp, project)
}

// leftOver stops and keeps the new version that a run that was ended left.
func (d Docker) leftOver(ctx context.Context, project, next string) error {
	if next == "" {
		return nil
	}
	return errors.Join(d.End(ctx, next), d.setAside(ctx, next, project))
}

func (d Docker) rename(ctx context.Context, id, role, project string) error {
	_, err := d.run(ctx, nil, "rename", id, d.name(role+"-"+project))
	return underWay(project, err)
}

// LabelCut is on an application's container: the entries whose servers are cut off from it, which a later version
// keeps cut off too.
const LabelCut = "uw.open.cut"

func (d Docker) cutOf(ctx context.Context, id string) (cut []string, err error) {
	out, err := d.run(ctx, nil, "inspect", "--format", `{{index .Config.Labels "`+LabelCut+`"}}`, id)
	if s := strings.TrimSpace(out); err == nil && s != "" && s != "<no value>" {
		err = json.Unmarshal([]byte(s), &cut)
	}
	if err != nil {
		err = fmt.Errorf("which servers are cut off from the application cannot be read: %w", err)
	}
	return cut, err
}

// End stops containers and keeps them; one that an earlier release started removes itself.
func (d Docker) End(ctx context.Context, ids ...string) error { return end(ctx, d.Output, ids...) }

func end(ctx context.Context, do Command, ids ...string) error {
	for _, id := range ids {
		_, stopped := do(ctx, "stop", "--time="+stopSeconds, id)
		if stopped == nil {
			continue
		}
		running, err := do(ctx, "inspect", "--format", "{{.State.Running}}", id)
		if err != nil || strings.TrimSpace(running) != "false" {
			return fmt.Errorf("the application could not be stopped: %w", errors.Join(stopped, err))
		}
	}
	return nil
}

// bound are the numbers on this machine that a container was made with, also when it does not run.
func (d Docker) bound(ctx context.Context, id string) (map[int]int, error) {
	out, err := d.run(ctx, nil, "inspect", "--format", "{{json .HostConfig.PortBindings}}", id)
	if err != nil {
		return nil, err
	}
	var ports map[string][]struct{ HostPort string }
	if s := strings.TrimSpace(out); s != "" {
		if err := json.Unmarshal([]byte(s), &ports); err != nil {
			return nil, fmt.Errorf("the ports of the application's container cannot be read: %w", err)
		}
	}
	numbers := map[int]int{}
	for inside, to := range ports {
		port, _ := strconv.Atoi(strings.TrimSuffix(inside, "/tcp"))
		for _, b := range to {
			if n, err := strconv.Atoi(b.HostPort); err == nil && n != 0 {
				numbers[port] = n
			}
		}
	}
	return numbers, nil
}

// everUp says whether a start in that container ever had the application up, so that the user may have typed into
// it. What cannot be read counts as yes.
func (d Docker) everUp(ctx context.Context, id string) bool {
	s, read := d.lastSeen(ctx, id)
	return !read || s.Up || s.Ever
}

// lastSeen is what the last start in that container wrote down, running or not.
func (d Docker) lastSeen(ctx context.Context, id string) (s Seen, read bool) {
	return s, json.Unmarshal([]byte(d.fileOf(ctx, id, seenFile)), &s) == nil
}

// startKept starts the kept container again. It is never removed here, whatever does not come up.
func (d Docker) startKept(ctx context.Context, project, id string, r Running, l Limits, cut []string) (Running, error) {
	c := r.Commands
	ever := d.everUp(ctx, id)
	if was, _ := d.lastSeen(ctx, id); d.refused == "" {
		d.refused = was.Refused
	}
	taken := func(what string) error {
		return fmt.Errorf("%s; %s was not started; what is in it is safe. Free the port, then: underswell project run %s", what, project, project)
	}
	// Looked at before the start: a start that a taken port refuses leaves the container without a network.
	ports, err := d.bound(ctx, id)
	if err != nil {
		return r, err
	}
	for _, n := range ports {
		if !free(n) {
			return r, taken("the port " + strconv.Itoa(n) + " is taken by another program")
		}
	}
	start := func() error {
		_, err := d.run(ctx, nil, "start", id)
		if err != nil && (strings.Contains(err.Error(), "port is already allocated") || strings.Contains(err.Error(), "address already in use")) {
			return taken(err.Error())
		}
		return err
	}
	if err := start(); err != nil {
		return r, err
	}
	ip, err := d.run(ctx, nil, "inspect", "--format", "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", id)
	if err == nil && strings.TrimSpace(ip) == "" {
		network, e := d.projectNetwork(ctx, project+runNet)
		if e == nil {
			_, e = d.run(ctx, nil, "network", "connect", strings.TrimPrefix(network, "--network="), id)
		}
		if err = e; err == nil {
			if err = d.End(ctx, id); err == nil {
				err = start()
			}
		}
		if err == nil {
			ip, err = d.run(ctx, nil, "inspect", "--format", "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", id)
			if err == nil && strings.TrimSpace(ip) == "" {
				err = fmt.Errorf("the application's container has no network; what is in it is safe")
			}
		}
	}
	if err == nil && !r.Image.Real {
		var had []string
		if had, err = d.cutOf(ctx, id); err == nil {
			err = d.Isolate(ctx, id, once(cut, c.Outside, had))
		}
	}
	if err != nil {
		return r, errors.Join(err, d.End(context.WithoutCancel(ctx), id))
	}
	d.kept = true
	r, err = d.bringUp(ctx, id, r, l)
	d.keepSeen(ctx, r, ever)
	return r, err
}

// Clean starts the newest version from its image and, once that is up, removes every earlier container.
func (d Docker) Clean(ctx context.Context, project string, l Limits, cut []string) (Running, error) {
	return d.runProject(ctx, project, l, cut, true)
}

// dropAll removes every application container of the project but the one with the ID keep.
func (d Docker) dropAll(ctx context.Context, project, keep string) error {
	ids, err := d.keptIDs(ctx, project, "app|before|next|swap|run|"+oldRole)
	for _, id := range ids {
		if id != keep {
			if e := d.Remove(ctx, id); e != nil {
				err = errors.Join(err, fmt.Errorf("an earlier container could not be removed: %w", e))
			}
		}
	}
	return err
}

// Before exchanges the application and the former version and starts that one.
func (d Docker) Before(ctx context.Context, project string, l Limits, cut []string) (r Running, err error) {
	all, err := d.images(ctx, project)
	if err != nil {
		return r, err
	}
	have, err := d.apps(ctx, project)
	if err != nil {
		return r, err
	}
	app, before := have["app"], have["before"]
	if before == "" {
		return r, fmt.Errorf("there is no former version of %s", project)
	}
	if err = d.leftOver(ctx, project, have["next"]); err != nil {
		return r, err
	}
	if have["swap"] != "" {
		return r, fmt.Errorf("an exchange of the versions of %s was cut short; first: underswell project run %s", project, project)
	}
	left := "" // the version that is gone back from: it is not tried again by itself
	if app != "" {
		var was Running
		if was, err = d.containerOf(ctx, all, app); err != nil {
			return r, err
		}
		left = was.Image.ID
		var had []string
		if had, err = d.cutOf(ctx, app); err != nil {
			return r, err
		}
		cut = once(cut, had, was.Commands.Outside)
		if err = d.End(ctx, app); err == nil {
			err = d.rename(ctx, app, "swap", project)
		}
	}
	if err == nil {
		err = d.rename(ctx, before, "app", project)
	}
	if err == nil && app != "" {
		err = d.rename(ctx, app, "before", project)
	}
	if err != nil {
		return r, err
	}
	if r, err = d.containerOf(ctx, all, before); err != nil {
		return r, err
	}
	d.refused = left
	r, err = d.startKept(ctx, project, before, r, l, cut)
	return d.withKept(ctx, project, r), err
}

// containerOf is what Run says of a kept container before it starts it: its own version and that one's commands.
func (d Docker) containerOf(ctx context.Context, all []Image, id string) (r Running, err error) {
	image, err := d.run(ctx, nil, "inspect", "--format", "{{.Image}}", id)
	if err != nil {
		return r, err
	}
	at := slices.IndexFunc(all, func(i Image) bool { return i.ID == strings.TrimSpace(image) })
	if at < 0 {
		return r, fmt.Errorf("the version of the kept application is not there (%q); it stays as it is", strings.TrimSpace(image))
	}
	r.Image, r.Container = all[at], id
	r.Behind, r.Later = place(all, at)
	r.Commands, err = d.Commands(ctx, r.Image.ID)
	r.Checked = d.checked(ctx, r.Image)
	return r, err
}

// place says of the version at all[at] whether the newest is another one, and whether no newer one is known to
// have failed.
func place(all []Image, at int) (behind, later bool) {
	other := func(i Image) bool { return !sameVersion(all, i.ID, all[at]) }
	last := all[len(all)-1]
	behind = other(last)
	return behind, behind && (last.Checked == "" || slices.ContainsFunc(all[at+1:], func(i Image) bool { return i.Passed && other(i) }))
}
