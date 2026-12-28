package openimage

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// seenFile is in the container of a started project, never in an image that goes on: what its start saw.
const seenFile = "/uw/run.json"

// Seen is what Run saw of the container it started. Without it nothing is known of that container: it may still be
// starting. Container is its ID.
type Seen struct {
	Container string `json:"container"`
	Up        bool   `json:"up"`                // it keeps running, and an application's start came up where there is one
	Address   string `json:"address"`           // of the page, "" when none came up
	Older     bool   `json:"older"`             // on the other machine of --on something older answered: nothing is proved
	Ever      bool   `json:"ever,omitempty"`    // an earlier start in this container had it up
	Refused   string `json:"refused,omitempty"` // the image that did not come up on this container's data
}

// cameUp: something keeps running, and an application's start came up where there is one.
func cameUp(r Running) bool {
	up := r.Up
	started := r.Steps[min(len(r.Commands.Services), len(r.Steps)):]
	if n := len(r.Commands.Starts); n > 0 {
		// One that runs on came up, or each of them ran to its end.
		started = started[:min(n, len(started))]
		up = up && (slices.ContainsFunc(started, func(o Outcome) bool { return o.Exit == 0 && !o.Ended }) ||
			!slices.ContainsFunc(started, func(o Outcome) bool { return !o.Ended }))
	}
	return up
}

// keepSeen puts that into the container, where the console reads it, whoever started the project. When it cannot be
// written the project is only said to be not checked.
func (d Docker) keepSeen(ctx context.Context, r Running, ever bool) {
	s := Seen{Container: r.Container, Up: cameUp(r), Ever: ever, Refused: d.refused, Older: slices.ContainsFunc(r.Steps, func(o Outcome) bool { return o.Exit == 0 && o.Older })}
	if i := slices.IndexFunc(r.Ports, func(p Published) bool { return p.Page }); i >= 0 {
		s.Address = "http://" + r.Ports[i].Address
	}
	data, err := json.Marshal(s)
	if err == nil {
		d.run(ctx, strings.NewReader(string(data)), "exec", "--interactive", "--user=0:0", r.Container, "sh", "-c", "cat >"+seenFile)
	}
}

var shown = regexp.MustCompile(`^https?://(localhost|127\.0\.0\.1):[0-9]{1,5}$`)

// publishedOnly is address when it is one of this machine with a port that Docker published for the container,
// else "": the record lies in the project's own container, which can write anything there.
func (d Docker) publishedOnly(ctx context.Context, id, address string) string {
	if !shown.MatchString(address) {
		return ""
	}
	number := address[strings.LastIndex(address, ":"):]
	ports, err := d.run(ctx, nil, "port", id)
	if err != nil || !slices.ContainsFunc(strings.Split(ports, "\n"), func(line string) bool { return strings.HasSuffix(line, number) }) {
		return ""
	}
	return address
}

// Seen reads what the start of the container with that ID saw; false: there is no record of it.
func (d Docker) Seen(ctx context.Context, id string) (s Seen, found bool) {
	out, err := d.most(oneFile).run(ctx, nil, "exec", "--user=0:0", id, "cat", seenFile)
	found = err == nil && json.Unmarshal([]byte(out), &s) == nil && s.Container == id
	if found && s.Address != "" {
		s.Address = d.publishedOnly(ctx, id, local(s.Address)) // local: of an older start
	}
	return s, found
}
