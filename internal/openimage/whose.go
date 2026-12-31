package openimage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Fact is what inspect says of a container that only Underswell makes without labels.
type Fact struct{ Format, Want string }

// Refused says why nothing was changed, in one sentence for the person.
type Refused struct {
	Sentence   string
	Unlabelled bool  // the volume is there and does not carry the label at all
	Cause      error // of a reading that failed
	Unknown    bool  // set by Unsure: whether the agent got the words is not known
}

func (r *Refused) Error() string {
	if r.Cause != nil {
		return r.Sentence + ": " + r.Cause.Error()
	}
	return r.Sentence
}

func (r *Refused) Unwrap() error { return r.Cause }

const unchanged = "nothing was changed"

// Stays puts into a refusal that came after something was saved what stays.
func Stays(err error, what string) error {
	var no *Refused
	if errors.As(err, &no) {
		no.Sentence = strings.Replace(no.Sentence, unchanged, what, 1)
	}
	return err
}

func unread(kind, name string, err error) error {
	return &Refused{Sentence: "Docker did not answer, so whose the " + kind + " " + name + " is could not be read; " + unchanged + ", try again", Cause: err}
}

// labels reads what {{json ...Labels}} printed, null for none. Values stay exact.
func labels(ctx context.Context, do Command, args ...string) (read map[string]string, err error) {
	said, err := do(ctx, args...)
	if err != nil {
		return nil, err
	}
	return read, json.Unmarshal([]byte(said), &read)
}

// Container gives the ID of Underswell's container of name, "" when there is none. Another's is an error.
func Container(ctx context.Context, do Command, name string, facts ...Fact) (string, error) {
	out, err := do(ctx, "ps", "--all", "--quiet", "--no-trunc", "--filter", "name=^/"+name+"$")
	if err != nil {
		return "", unread("container", name, err)
	}
	id := strings.TrimSpace(out)
	if id == "" {
		return "", nil
	}
	has, err := labels(ctx, do, "container", "inspect", "--format", "{{json .Config.Labels}}", id)
	if err != nil {
		return "", unread("container", name, err)
	}
	if role := has["uw.role"]; role == "open" || role == "open-job" || has[LabelProject] != "" {
		return id, nil
	}
	for _, f := range facts {
		said, err := do(ctx, "container", "inspect", "--format", f.Format, id)
		if err != nil {
			return "", unread("container", name, err)
		}
		if said == f.Want || said == fmt.Sprintln(f.Want) { // one final newline of docker
			return id, nil
		}
	}
	return "", &Refused{Sentence: "Underswell did not make the container " + name + ": rename or remove it yourself, then try again"}
}

// Clear removes what an earlier run of Underswell left under name, by the ID that was read.
func (d Docker) Clear(ctx context.Context, name string) error {
	id, err := Container(ctx, d.Output, name)
	if err != nil || id == "" {
		return err
	}
	if err := d.Remove(ctx, id); err != nil { // the name is still taken: what makes a container of it next cannot
		return fmt.Errorf("the earlier container %s could not be removed: %w", name, err)
	}
	return nil
}

// Volume is an error unless the volume of name, which is there, carries Underswell's label with value.
func Volume(ctx context.Context, do Command, name, label, value string) error {
	has, err := labels(ctx, do, "volume", "inspect", "--format", "{{json .Labels}}", name)
	if err != nil {
		return unread("volume", name, err)
	}
	got, labelled := has[label]
	if labelled && got == value {
		return nil
	}
	return &Refused{Sentence: "Underswell did not make the volume " + name + ": remove it yourself or choose another project name, then try again", Unlabelled: !labelled}
}

// Free asks, before the first effect of an operation, whose the containers and the Stop volume that it will use are.
func Free(ctx context.Context, do Command, job string, containers ...string) error {
	for _, name := range containers {
		if _, err := Container(ctx, do, name); err != nil {
			return err
		}
	}
	_, err := holdThere(ctx, do, job)
	return err
}
