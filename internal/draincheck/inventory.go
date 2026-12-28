package draincheck

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"underswell/internal/sandbox"
)

// Resource is one Docker object as the drain check observes it: its kind (container, network or
// volume), its identity, its name and its labels. A container's or network's identity is its full
// ID (a name can be reused by a replacement); a volume's is its name, and its ID is empty. The two
// observations compare every field. It is an observation, never stored.
type Resource struct {
	Kind, ID, Name string
	Labels         map[string]string
}

// Inventory is the drain check's only way to Docker: it lists and inspects. It has no method that
// creates, starts, stops, removes, executes in, copies or prunes anything, and it is not the
// engine's Sandboxes; a permanent guard keeps it so.
type Inventory interface {
	// Resources returns every container, network and volume of the daemon with its labels,
	// sorted by kind and name, or an error and no resources: never a part of the inventory.
	Resources(ctx context.Context) ([]Resource, error)
}

// ErrReadFailed is a listing or an inspection that did not answer.
var ErrReadFailed = errors.New("read failed")

// IncompleteError names the objects that were listed but that their inspection did not return.
type IncompleteError struct{ Names []string }

func (e *IncompleteError) Error() string {
	return "the inventory is incomplete: " + strings.Join(e.Names, ", ")
}

// Runner is the one call of sandbox.Docker the inventory uses.
type Runner interface {
	Run(ctx context.Context, stdin io.Reader, args ...string) (sandbox.Result, error)
}

// DockerInventory is the Inventory over the docker CLI. It issues `<kind> ls` and
// `<kind> inspect` only.
type DockerInventory struct{ Docker Runner }

// inventoryKinds are the kinds listed, in report order. Containers and networks are listed by
// full ID (a name can be reused), volumes by name (their identity).
var inventoryKinds = []string{"container", "network", "volume"}

// Resources lists then inspects every object of each kind.
func (d DockerInventory) Resources(ctx context.Context) ([]Resource, error) {
	var missing []string
	var out []Resource
	for _, kind := range inventoryKinds {
		got, gone, err := d.kind(ctx, kind)
		if err != nil {
			return nil, err
		}
		out = append(out, got...)
		for _, k := range gone {
			missing = append(missing, kind+" "+k)
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		return nil, &IncompleteError{Names: missing}
	}
	slices.SortFunc(out, func(a, b Resource) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

// accept turns one inspected object of kind into a Resource and its key, or returns an empty key
// when the object lacks a field of its kind's structure: a container needs Id, a non-empty Name and
// an object Config; a network Id, a non-empty Name and Labels; a volume a non-empty Name and
// Labels. An absent field does not decode (json.Unmarshal of nothing is an error). A label map may
// be null, which is how Docker prints an object without labels. No listed key is empty, so an empty
// key is never accepted, an empty Id included.
func accept(kind string, raw map[string]json.RawMessage) (Resource, string) {
	var id, name string
	var labels map[string]string
	if json.Unmarshal(raw["Name"], &name) != nil || name == "" {
		return Resource{}, ""
	}
	if kind != "volume" && json.Unmarshal(raw["Id"], &id) != nil {
		return Resource{}, ""
	}
	if kind == "container" {
		var config *struct{ Labels map[string]string }
		if json.Unmarshal(raw["Config"], &config) != nil || config == nil {
			return Resource{}, ""
		}
		labels = config.Labels
	} else if json.Unmarshal(raw["Labels"], &labels) != nil {
		return Resource{}, ""
	}
	if labels == nil {
		labels = map[string]string{}
	}
	key := id
	if kind == "volume" {
		key = name
	}
	return Resource{Kind: kind, ID: id, Name: strings.TrimPrefix(name, "/"), Labels: labels}, key
}

// kind lists and inspects one kind, returning its resources and the listed keys that the
// inspection did not return whole.
func (d DockerInventory) kind(ctx context.Context, kind string) ([]Resource, []string, error) {
	list := []string{kind, "ls", "--quiet"}
	if kind != "volume" {
		list = append(list, "--no-trunc")
	}
	if kind == "container" {
		list = append(list, "--all")
	}
	res, err := d.Docker.Run(ctx, nil, list...)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: docker %s ls", ErrReadFailed, kind)
	}
	keys := strings.Fields(res.Stdout)
	if len(keys) == 0 {
		return nil, nil, nil
	}
	res, runErr := d.Docker.Run(ctx, nil, append([]string{kind, "inspect"}, keys...)...)
	var objs []map[string]json.RawMessage
	if err := json.Unmarshal([]byte(res.Stdout), &objs); err != nil {
		return nil, nil, fmt.Errorf("%w: docker %s inspect", ErrReadFailed, kind)
	}
	listed := map[string]bool{}
	for _, k := range keys {
		listed[k] = true
	}
	found := map[string]bool{}
	out := make([]Resource, 0, len(objs))
	for _, raw := range objs {
		r, key := accept(kind, raw)
		if !listed[key] || found[key] {
			continue
		}
		found[key] = true
		out = append(out, r)
	}
	var gone []string
	for _, k := range keys {
		if !found[k] {
			gone = append(gone, k)
		}
	}
	if runErr != nil && len(gone) == 0 {
		return nil, nil, fmt.Errorf("%w: docker %s inspect", ErrReadFailed, kind)
	}
	return out, gone, nil
}
