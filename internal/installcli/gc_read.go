package installcli

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"underswell/internal/openimage"
	"underswell/internal/prep"
)

// GCOptions are the two flags of the command that will call gcRun: nothing is removed without Apply, and
// the dependency volumes are chosen only with Volumes.
type GCOptions struct{ Apply, Volumes bool }

// gcRead asks the daemon for what selectGC needs. It changes nothing.
func gcRead(ctx context.Context, env Env, opt GCOptions) (GCInput, error) {
	in := GCInput{Now: env.Now(), WithVolumes: opt.Volumes, InUse: map[string]bool{}, Protected: map[string]bool{}, Dangling: map[string]bool{}, Ours: map[string]bool{}, Named: map[string]string{}}
	res, err := must(ctx, env.Runner, "list the composed images", imageListCmd(composedImageLabel))
	if err != nil {
		return in, err
	}
	if in.Images, err = parseImageRows(res.Stdout); err != nil {
		return in, err
	}
	composed := make([]string, len(in.Images))
	for i, image := range in.Images {
		composed[i] = image.ID
	}
	if _, err := gcTags(ctx, env, &in, composed); err != nil {
		return in, err
	}
	for _, image := range env.Images.table() {
		if _, digest, ok := strings.Cut(image, "@"); ok {
			in.Protected[digest] = true
		}
	}
	if err := openImages(ctx, env, &in); err != nil {
		return in, err
	}
	ids, err := must(ctx, env.Runner, "list the containers", docker("ps", "--all", "--quiet", "--no-trunc"))
	if err != nil {
		return in, err
	}
	if list := strings.Fields(ids.Stdout); len(list) > 0 {
		used, err := must(ctx, env.Runner, "read the images the containers use", docker(append([]string{"container", "inspect", "--format", "{{.Image}}"}, list...)...))
		if err != nil {
			return in, err
		}
		for _, id := range strings.Fields(used.Stdout) {
			in.InUse[id] = true
		}
	}
	d, _ := openDocker(env)
	kept := cmp.Or(d.Prefix, "uw-open-")
	apps, err := must(ctx, env.Runner, "list the kept applications", docker("ps", "--all", "--size", "--filter", "name=^/"+kept+"(app|before|swap|old-[0-9T.]+)-", "--format", "{{.Names}} {{.Size}}"))
	if err != nil {
		return in, err
	}
	for _, line := range strings.Split(strings.TrimSpace(apps.Stdout), "\n") {
		if line != "" {
			in.Apps = append(in.Apps, strings.TrimPrefix(line, kept))
		}
	}
	aside, err := must(ctx, env.Runner, "list the containers of refused turns", docker("ps", "--all", "--no-trunc", "--size", "--filter", "name=^/"+kept+openimage.RefusedName,
		"--format", "{{.Names}}\t{{.ID}}\t{{.Label \"uw.role\"}}\t{{.Label \""+openimage.LabelProject+"\"}}\t{{.Size}}"))
	if err != nil {
		return in, err
	}
	for _, line := range strings.Split(strings.TrimSpace(aside.Stdout), "\n") {
		if r, ok := refusedBox(kept, line); ok {
			in.Refused = append(in.Refused, r)
		}
	}
	up, err := must(ctx, env.Runner, "look for the application", docker("ps", "--filter", "name=^"+appContainer+"$", "--filter", "status=running", "--format", "{{.Names}}"))
	if err != nil {
		return in, err
	}
	in.ServerUp = strings.TrimSpace(up.Stdout) != ""
	if !opt.Volumes {
		return in, nil
	}
	all, err := must(ctx, env.Runner, "list the volumes", volumeListCmd())
	if err != nil {
		return in, err
	}
	in.Volumes = strings.Fields(all.Stdout)
	ours, err := must(ctx, env.Runner, "list the volumes that Underswell made", docker("volume", "ls", "--filter", "label="+prep.LabelDeps, "--format", "{{.Name}}"))
	if err != nil {
		return in, err
	}
	for _, name := range strings.Fields(ours.Stdout) {
		in.Ours[name] = true
	}
	free, err := must(ctx, env.Runner, "list the volumes no container mounts", docker("volume", "ls", "--filter", "dangling=true", "--format", "{{.Name}}"))
	if err != nil {
		return in, err
	}
	for _, name := range strings.Fields(free.Stdout) {
		in.Dangling[name] = true
	}
	return in, nil
}

// gcTags reads the names of the images. One with a name that the product does not write (a
// time, passed, composition) goes into in.Named; theirs have only such names.
func gcTags(ctx context.Context, env Env, in *GCInput, ids []string) (theirs map[string]bool, err error) {
	theirs = map[string]bool{}
	if len(ids) == 0 {
		return theirs, nil
	}
	res, err := must(ctx, env.Runner, "read the image names", docker(append([]string{"image", "inspect", "--format", "{{.Id}} {{json .RepoTags}}"}, ids...)...))
	if err != nil {
		return nil, err
	}
	d, _ := openDocker(env)
	written := regexp.MustCompile(`^(uw-composed:[0-9a-f]{12}|` + regexp.QuoteMeta(cmp.Or(d.Prefix, "uw-open-")) + `[a-z0-9-]+:(passed|[0-9]{8}T[0-9]{6}[.][0-9]{9}))$`)
	for line := range strings.Lines(res.Stdout) {
		id, list, _ := strings.Cut(strings.TrimSpace(line), " ")
		var names []string
		if err := json.Unmarshal([]byte(list), &names); err != nil {
			return nil, fmt.Errorf("image names: %w", err)
		}
		theirs[id] = len(names) > 0
		for _, name := range names {
			if written.MatchString(name) {
				theirs[id] = false
			} else {
				in.Named[id] = name
			}
		}
	}
	return theirs, nil
}

// keptRefusal is a container that was set apart: only one whose name, ID, role and project agree is named.
type keptRefusal struct{ Name, ID, Size string }

func refusedBox(kept, line string) (keptRefusal, bool) {
	f := strings.Split(line, "\t")
	if len(f) != 5 || len(f[1]) < 12 || !openimage.OpenRole(f[2]) {
		return keptRefusal{}, false
	}
	project, named := strings.CutPrefix(f[0], kept+openimage.RefusedName)
	project, suffixed := strings.CutSuffix(project, "-"+f[1][:12])
	if !named || !suffixed || project == "" || f[3] != "" && f[3] != project {
		return keptRefusal{}, false
	}
	return keptRefusal{f[0], f[1], f[4]}, true
}
