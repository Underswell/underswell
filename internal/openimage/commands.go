package openimage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"path"
	"slices"
	"strconv"
	"strings"
)

// CommandsFile is where the image says how the project is run.
const CommandsFile = "/uw/project.json"

// Step is one thing to start: a shell command, and how it is seen to be up: the shell command Ready ends with
// zero, or else Port accepts a connection. With neither, the command runs to its end.
type Step struct {
	Cmd, Ready string
	Port       int

	at string // the machine its port is on; "": this container
}

// Commands is /uw/project.json. Env values are literal. User "root" runs services, install, build, start and tests
// as root, anything else as the ordinary user dev. Setup prepared the machine and stays in the image. Fields this form does not name are in Other.
type Commands struct {
	What, User, TestOne, Report                                                    string
	Env                                                                            map[string]string
	Services, Starts                                                               []Step // the starts come after install and build
	Setup, Install, Build, TestAll, Checks, Outside, Changed, Needs, Later, Output []string
	Data, Example                                                                  []string // Example: file and name of one test that passes
	Other                                                                          map[string]json.RawMessage

	Host string `json:"-"` // of --on: the machine the application runs on; "": the container

	// ByFile stands for TestOne where files need different commands: a folder or an ending of the file, its command.
	ByFile map[string]string `json:",omitempty"`
}

// inProject is a file as it is compared with the keys of ByFile.
func inProject(file string) string { return strings.TrimPrefix(path.Clean(file), "/project/") }

// OneFor is the single command for file: TestOne, or of ByFile the one with the longest key that fits: a key that
// ends in "/" begins the file's path, any other ends it; "": none fits.
func (c Commands) OneFor(file string) string {
	cmd, long := c.TestOne, -1
	file = inProject(file)
	for _, key := range slices.Sorted(maps.Keys(c.ByFile)) {
		fits := strings.HasSuffix
		if strings.HasSuffix(key, "/") {
			fits = strings.HasPrefix
		}
		if len(key) > long && fits(file, key) {
			cmd, long = c.ByFile[key], len(key)
		}
	}
	return cmd
}

// ParseCommands reads the file. An agent wrote it, so the reading is tolerant: a single value stands for a list
// of one, a string for a step, and a value of another kind is kept as its text. Only a file that is no JSON
// object is an error.
func ParseCommands(data []byte) (c Commands, err error) {
	if err := json.Unmarshal(data, &c.Other); err != nil {
		return c, fmt.Errorf("%s: %w", CommandsFile, err)
	}
	take := func(key string) (v any) {
		json.Unmarshal(c.Other[key], &v)
		delete(c.Other, key)
		return v
	}
	list := func(key string) []any {
		names := keys(c.Other[key])
		return items(take(key), names)
	}
	c.What, c.User, c.Report = text(take("what")), text(take("user")), text(take("report"))
	one := take("test_one")
	if m, ok := one.(map[string]any); ok && m["cmd"] == nil {
		c.ByFile = map[string]string{}
		for key, v := range m { // only words are a command: true is one for a shell, and it always ends well
			if strings.HasSuffix(key, "/") {
				key = inProject(key) + "/"
			}
			if cmd, _ := v.(string); key != "" {
				c.ByFile[key] = strings.TrimSpace(cmd) // "": its files have none, whatever a shorter key says
			}
		}
	} else {
		c.TestOne = text(one)
	}
	for key, to := range map[string]*[]string{"setup": &c.Setup, "install": &c.Install, "build": &c.Build,
		"test_all": &c.TestAll, "checks": &c.Checks, "changed": &c.Changed, "needs": &c.Needs, "later": &c.Later, "output": &c.Output, "example": &c.Example} {
		for _, v := range list(key) {
			if t := text(v); t != "" {
				*to = append(*to, t)
			}
		}
	}
	if v := list("data"); c.Other != nil && v != nil { // absent: nil, which is not the same as none
		c.Data = []string{}
		for _, v := range v {
			if t := text(v); t != "" {
				c.Data = append(c.Data, t)
			}
		}
	}
	c.Outside = outsideNames(data)
	delete(c.Other, "outside")
	env, _ := take("env").(map[string]any)
	c.Env = map[string]string{}
	for k, v := range env {
		if name, _, _ := strings.Cut(k, "="); name != OnVariable { // the image's label alone names the machine
			c.Env[k] = text(v)
		}
	}
	for _, v := range list("services") {
		if s := step(v); s.Cmd != "" {
			c.Services = append(c.Services, s)
		}
	}
	for _, v := range list("start") {
		if s := step(v); s.Cmd != "" {
			c.Starts = append(c.Starts, s)
		}
	}
	return c, nil
}

// outsideNames is the servers that Targets finds in any string of any "outside" of the file, a JSON object; an
// object's keys do not count. The strings themselves go no further: a connection string holds its password.
func outsideNames(data []byte) []string {
	var found []string
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber() // no number is too large to be passed over
	var walk func(top, take bool)
	walk = func(top, take bool) {
		t, _ := d.Token()
		if s, ok := t.(string); ok && take && s != "" {
			found = append(found, s)
		}
		for object := t == json.Delim('{'); (object || t == json.Delim('[')) && d.More(); {
			key := json.Token(nil)
			if object {
				key, _ = d.Token()
			}
			walk(false, take || top && key == "outside")
		}
		if t == json.Delim('{') || t == json.Delim('[') {
			d.Token()
		}
	}
	walk(true, false)
	names, addresses := Targets(found)
	return append(names, addresses...)
}

// keys are the names of an object in the order of the file, which is the order that the agent means.
func keys(raw json.RawMessage) (names []string) {
	d := json.NewDecoder(bytes.NewReader(raw))
	if t, _ := d.Token(); t != json.Delim('{') {
		return nil
	}
	for d.More() {
		t, _ := d.Token()
		name, _ := t.(string)
		names = append(names, name)
		if err := d.Decode(new(json.RawMessage)); err != nil {
			return names
		}
	}
	return names
}

// items is a value as a list; an object that is no step itself is the list of its values in the order of names.
func items(v any, names []string) []any {
	switch v := v.(type) {
	case nil:
		return nil
	case []any:
		return v
	case map[string]any:
		if v["cmd"] == nil {
			var out []any
			for _, k := range names {
				out = append(out, v[k])
			}
			return out
		}
	}
	return []any{v}
}

func text(v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case string:
		return v
	case map[string]any:
		if cmd := text(v["cmd"]); cmd != "" {
			return cmd
		}
		var parts []string
		for _, k := range slices.Sorted(maps.Keys(v)) {
			parts = append(parts, text(v[k]))
		}
		return strings.Join(parts, " ")
	case []any:
		var parts []string
		for _, e := range v {
			parts = append(parts, text(e))
		}
		return strings.Join(parts, " ")
	}
	out, _ := json.Marshal(v)
	return string(out)
}

func step(v any) Step {
	m, ok := v.(map[string]any)
	if !ok {
		return Step{Cmd: text(v)}
	}
	port, _ := strconv.Atoi(text(m["port"]))
	return Step{Cmd: text(m["cmd"]), Ready: text(m["ready"]), Port: port}
}

// ErrStored: the names stored with an image cannot be read. Nothing goes on then; no agent can repair it.
var ErrStored = errors.New("the servers that are cut off cannot be read")

// CutChange is the change of a commit that stores the servers of cut under LabelCut: only what Targets reads of
// them, so no password goes into an image and the line needs no escape. Linux takes no argument of 128 KB.
func CutChange(cut []string) ([]string, error) {
	list, err := cutList(cut)
	if err != nil || list == "" {
		return nil, err
	}
	return []string{"LABEL " + LabelCut + "='" + list + "'"}, nil
}

// cutList is the value of that label, "" when there is no server.
func cutList(cut []string) (string, error) {
	names, addresses := Targets(cut)
	if names = append(names, addresses...); len(names) == 0 {
		return "", nil
	}
	list, _ := json.Marshal(names)
	if len(list) > 100000 {
		return "", fmt.Errorf("%d names of outside servers to cut off are too many to be stored with the project's image", len(names))
	}
	return string(list), nil
}

// storedCut reads what imageLabels found under LabelCut: a JSON list of names in the form that Targets gives.
// Anything else is an error, never an empty list.
func storedCut(image string, stored *string) (cut []string, err error) {
	if stored == nil {
		return nil, nil
	}
	ok := json.Unmarshal([]byte(*stored), &cut) == nil && cut != nil
	for _, name := range cut {
		names, addresses := Targets([]string{name})
		ok = ok && slices.Equal(append(names, addresses...), []string{name})
	}
	if !ok {
		return nil, fmt.Errorf("%w for the image %s: the label %s is no list of server names", ErrStored, image, LabelCut)
	}
	return cut, nil
}

// Listed is one reading of an image's servers to cut off. Why is Underswell's own sentence, "": the list was read,
// or there is no file. What cat or docker print can hold what the file holds.
type Listed struct {
	Names []string
	File  bool
	Why   string
	// Failed is a reading that docker itself did not do: the next one may.
	Failed bool
	// Broken is ErrStored, of the names stored with the image.
	Broken error
}

// Listed reads the image's list: the file's names and those stored with the image.
func (d Docker) Listed(ctx context.Context, image string) Listed {
	l := d.listedFile(ctx, image)
	_, _, stored, err := d.imageLabels(ctx, image)
	if err != nil {
		l.Broken = fmt.Errorf("%w for the image %s, because docker image inspect failed", ErrStored, image)
		return l
	}
	had, err := storedCut(image, stored)
	l.Names, l.Broken = append(l.Names, had...), err
	return l
}

// listedFile is the file's part of it. No file is only cat's own word for it, with nothing read.
func (d Docker) listedFile(ctx context.Context, image string) Listed {
	run := []string{"run", "--rm", "--network=none"}
	out, err := d.most(oneFile).run(ctx, nil, append(run, "--entrypoint=cat", "--env=LC_ALL=C", image, CommandsFile)...) // cat's sentence in English
	unread := Listed{Why: "project.json could not be read"}
	switch {
	case errors.Is(err, errTooMuch): // by the file, or by what was printed about it
		out, err = d.most(oneFile+1).run(ctx, nil, append(run, "--entrypoint=head", image, "-c", strconv.Itoa(oneFile+1), CommandsFile)...)
		if err == nil && len(out) > oneFile {
			return Listed{File: true, Why: "project.json is more than 64 KB, the most that can be read"}
		}
		return unread
	case err != nil:
		var exit *exec.ExitError
		for _, cat := range []string{"cat: " + CommandsFile, "cat: can't open '" + CommandsFile + "'"} {
			if out == "" && errors.As(err, &exit) && exit.ExitCode() == 1 && strings.Contains(err.Error(), cat+": No such file or directory") {
				return Listed{}
			}
		}
		unread.Failed = !errors.As(err, &exit) || exit.ExitCode() == 125
		return unread
	}
	c, err := ParseCommands([]byte(out))
	if err != nil || c.Other == nil {
		return Listed{File: true, Why: "project.json is not a JSON object"}
	}
	return Listed{Names: c.Outside, File: true}
}

// ErrReading is a failure of docker while the commands are read. Nothing that was printed is in it: it can
// hold what the file holds.
var ErrReading = errors.New("the commands of the image could not be read, because docker failed")

// Commands reads the file of an image.
func (d Docker) Commands(ctx context.Context, image string) (Commands, error) {
	out, err := d.most(oneFile).run(ctx, nil, "run", "--rm", "--network=none", "--entrypoint=cat", image, CommandsFile)
	if err != nil {
		var exit *exec.ExitError // only 125 is docker's own failure
		switch {
		case ctx.Err() != nil:
			return Commands{}, ctx.Err()
		case !errors.Is(err, errTooMuch) && (!errors.As(err, &exit) || exit.ExitCode() == 125):
			return Commands{}, ErrReading
		}
		return Commands{}, fmt.Errorf("the image has no commands yet: %w", err)
	}
	c, err := ParseCommands([]byte(out))
	if err != nil {
		return c, err
	}
	on, _, stored, err := d.imageLabels(ctx, image)
	if err == nil {
		err = c.SetMachine(on)
	} else if err = ctx.Err(); err == nil {
		err = ErrReading
	}
	// What earlier preparations listed stays cut off beside what the file says now.
	had, broken := storedCut(image, stored)
	if c.Outside = once(c.Outside, had); err == nil {
		err = broken
	}
	return c, err
}
