package openimage

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A project whose commands run on another machine by SSH: this container is the agent's desk, and "ssh win" and "scp
// ... win:" (or "machine") lead to that machine. LabelOn is its user@host[:port], on every image of the project;
// LabelSystem is what uname said there, and a project without it is on Windows. The key is in a volume of its own,
// mounted read-only at onDir: never in an image or an argument.

const (
	LabelOn     = "uw.open.on"
	LabelSystem = "uw.open.system"
	onDir       = "/uw/on" // the base image's ssh configuration includes onDir/config
)

// OnVariable gives a project's container its image's LabelOn: the judge runs inside and cannot read labels.
const OnVariable = "UW_OPEN_ON"

// SetMachine takes the image's LabelOn: what the services and the application's start need is looked at there.
// A label that cannot be used is an error: it is never read as a project that runs here.
func (c *Commands) SetMachine(on string) error {
	if err := CheckOn(on); on != "" && err != nil {
		return fmt.Errorf("the image's label %s: %w", LabelOn, err)
	}
	_, c.Host, _ = SplitAddress(on)
	if on != "" && c.Env != nil { // for every container made from these commands: a task's, a check's, the application's
		c.Env[OnVariable] = on
	}
	for _, steps := range [][]Step{c.Services, c.Starts} {
		for i := range steps {
			steps[i].at = c.Host
		}
	}
	return nil
}

// machine takes, from one answer, the machine for both the ports and the container's variable.
func (d Docker) machine(c *Commands, inspection string) (Image, error) {
	found := d.ParseImages(inspection)
	// Strict: the whole of what stands between the one " on=" and the next field is the label.
	_, label, _ := strings.Cut(strings.TrimSpace(inspection), " on=")
	label, _, _ = strings.Cut(label, " system=")
	if len(found) != 1 || strings.Count(inspection, " on=") != 1 {
		return Image{}, fmt.Errorf("no machine read from %q", inspection)
	}
	return found[0], c.SetMachine(label)
}

var onPattern = regexp.MustCompile(`^[A-Za-z0-9._\\-]+@[A-Za-z0-9._-]+(?::([1-9][0-9]{0,4}))?$`)

// CheckOn refuses what cannot stand in an ssh configuration as USER@HOST or USER@HOST:PORT, a port of 1 to 65535.
func CheckOn(on string) error {
	m := onPattern.FindStringSubmatch(on)
	if m != nil {
		if port, _ := strconv.Atoi(m[1]); port <= 65535 {
			return nil
		}
	}
	return fmt.Errorf("--on takes USER@HOST or USER@HOST:PORT, not %q", on)
}

func (d Docker) onVolume(project string) string { return d.name("on-" + project) }

// onImage are the image's LabelOn and LabelProject; on is "" for a project that runs in its containers.
func (d Docker) onImage(ctx context.Context, image string) (on, project string, err error) {
	on, project, _, err = d.imageLabels(ctx, image)
	return on, project, err
}

// cutMark stands before the stored names in what imageLabels asks for: it tells an empty label from none.
const cutMark = " uw-cut="

// imageLabels is onImage and, in stored, cutMark's word of the label LabelCut: nil is an image without it.
func (d Docker) imageLabels(ctx context.Context, image string) (on, project string, stored *string, err error) {
	out, err := d.run(ctx, nil, "image", "inspect", "--format",
		`{{with index .Config.Labels "`+LabelOn+`"}}{{.}}{{end}} {{index .Config.Labels "`+LabelProject+`"}}`+
			`{{range $k, $v := .Config.Labels}}{{if eq $k "`+LabelCut+`"}}`+cutMark+`{{$v}}{{end}}{{end}}`, image)
	out, list, found := strings.Cut(out, cutMark)
	if found {
		list = strings.TrimSpace(list)
		stored = &list
	}
	on, project = parseOn(out)
	return on, project, stored, err
}

// parseOn keeps an empty first field: an ordinary project has no machine.
func parseOn(out string) (on, project string) {
	on, project, _ = strings.Cut(strings.TrimRight(out, "\r\n"), " ")
	return on, project
}

// keyEntries is all that KeepKey writes into a key volume, a folder's name ending in "/".
var keyEntries = []string{"root/", "root/key", "dev/", "dev/key", "known_hosts", "config"}

// ForeignEntry is one entry of the project's key volume that is not of keyEntries, "" when there is none. It lists
// every entry, dot files too, each ended by a NUL, and follows no link.
func (d Docker) ForeignEntry(ctx context.Context, image, project string) (string, error) {
	out, err := d.most(oneReport).run(ctx, nil, "run", "--rm", "--network=none", "--user=0:0",
		"--volume="+d.onVolume(project)+":/from:ro", "--entrypoint=find", image, "/from", "-mindepth", "1", "-printf", `%y %P\0`)
	if err != nil {
		return "", err
	}
	if out != "" && !strings.HasSuffix(out, "\x00") {
		return "", errors.New("the list of what it holds came cut")
	}
	for _, entry := range strings.Split(strings.TrimSuffix(out, "\x00"), "\x00") {
		kind, name, _ := strings.Cut(entry, " ")
		if kind == "d" {
			name += "/"
		}
		if entry != "" && (kind != "d" && kind != "f" || !slices.Contains(keyEntries, name)) {
			return name, nil
		}
	}
	return "", nil
}

// KeepKey fills the project's key volume. ssh reads only a key that nobody else can, and root and dev both run
// commands: each account has its own copy, and the configuration takes the one of the account that asks.
func (d Docker) KeepKey(ctx context.Context, image, project, on string, key, knownHosts []byte) error {
	user, host, port := SplitAddress(on)
	config := "Host win machine\n" + keyOwner(host, user, port) + "  IdentityFile " + onDir + "/%u/key\n" +
		"  UserKnownHostsFile " + onDir + "/known_hosts\n  GlobalKnownHostsFile /dev/null\n  StrictHostKeyChecking yes\n" +
		"  IdentitiesOnly yes\n  BatchMode yes\n  PasswordAuthentication no\n  ForwardAgent no\n"
	var files bytes.Buffer
	w := tar.NewWriter(&files)
	data := map[string][]byte{"root/key": key, "dev/key": key, "known_hosts": knownHosts, "config": []byte(config)}
	for _, name := range keyEntries {
		h := &tar.Header{Name: name, Mode: 0o644, Size: int64(len(data[name])), Typeflag: tar.TypeReg}
		if strings.HasSuffix(name, "/") {
			h.Mode, h.Typeflag = 0o755, tar.TypeDir
		} else if strings.HasSuffix(name, "/key") {
			h.Mode = 0o600
			if name == "dev/key" {
				h.Uid, h.Gid = devID, devID
			}
		}
		w.WriteHeader(h)
		w.Write(data[name])
	}
	w.Close()
	_, err := d.run(ctx, &files, "run", "--rm", "--interactive", "--network=none", "--user=0:0",
		"--volume="+d.onVolume(project)+":/to", "--entrypoint=tar", image, "-xpf", "-", "-C", "/to")
	return err
}

// System asks the project's machine, the way the agent will reach it, which system it is: "Darwin" or "Linux", and
// "" for any other answer, also none to uname: Windows. Only the machine's own answer decides: a machine that ssh
// did not reach, a failure here, a signal or a cancellation is an error.
func (d Docker) System(ctx context.Context, image, project string) (string, error) {
	// ssh's error output is what the machine chooses to send: it is dropped in the container.
	out, err := d.most(oneReport).run(ctx, nil, "run", "--rm", "--user=0:0", "--volume="+d.onVolume(project)+":"+onDir+":ro",
		"--entrypoint=sh", image, "-c", "exec 2>/dev/null; exec timeout 30 ssh -o ConnectTimeout=10 win uname -s")
	var e *exec.ExitError
	// The machine's own statuses are 1 to 123 (cmd and PowerShell answer 1 to an unknown command). 124: the time
	// limit; 125: docker's own; 126, 127: not run here; above 128, or none: a signal; 255: ssh's own.
	if err != nil && !(ctx.Err() == nil && errors.As(err, &e) && e.ExitCode() > 0 && e.ExitCode() < 124) {
		return "", err
	}
	if said := strings.Fields(out); err == nil && len(said) > 0 {
		if s := said[len(said)-1]; s == "Darwin" || s == "Linux" {
			return s, nil
		}
	}
	return "", nil
}
