package prep

import (
	"context"
	"errors"
	"strings"
	"time"

	"underswell/internal/sandbox"
)

// prepKinds are the kinds of object a run labels, in the order they can be removed: containers, then the network
// they were on, then the volumes they mounted.
var prepKinds = [][2][]string{
	{{"ps", "--all"}, {"rm", "--force"}},
	{{"network", "ls"}, {"network", "rm"}},
	{{"volume", "ls"}, {"volume", "rm"}},
}

// listed is the names, or a label's values, of one kind of object under a filter.
func listed(ctx context.Context, d sandbox.Docker, list []string, format, filter string) ([]string, error) {
	r, err := d.Run(ctx, nil, append(list[:len(list):len(list)], "--format", format, "--filter="+filter)...)
	if err != nil {
		return nil, errors.New("prep: docker " + strings.Join(list, " ") + ": " + strings.TrimSpace(r.Stderr))
	}
	return strings.Fields(r.Stdout), nil
}

// name is the format of an object's name, by its kind.
func name(list []string) string {
	if list[0] == "ps" {
		return "{{.Names}}"
	}
	return "{{.Name}}"
}

// cleanup removes every object that carries the run's label, outside a context that may have ended, and checks that
// nothing is left. An object already gone is fine: the check is what counts.
func cleanup(ctx context.Context, d sandbox.Docker, id string) error {
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer cancel()
	filter, left := "label="+LabelPrep+"="+id, []string{}
	for _, k := range prepKinds {
		names, err := listed(cctx, d, k[0], name(k[0]), filter)
		for _, n := range names {
			d.Run(cctx, nil, append(k[1][:len(k[1]):len(k[1])], n)...)
		}
		if err == nil {
			names, err = listed(cctx, d, k[0], name(k[0]), filter)
		}
		if err != nil {
			return err
		}
		left = append(left, names...)
	}
	if len(left) > 0 {
		return errors.New("prep: objects of the preparation run " + id + " are left: " + strings.Join(left, ", "))
	}
	return nil
}
