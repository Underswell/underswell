package prep

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"underswell/internal/sandbox"
)

// labelOf is the listing format of a label's value.
func labelOf(name string) string { return "{{.Label " + strconv.Quote(name) + "}}" }

// Recover is the start-up recovery of preparations, while none runs: the objects of every run that did not end are
// removed as its cleanup removes them, and every cache volume whose key no dependency-preparation entry records is
// removed (its run did not end, so the cache is not whole). It gives the runs and the volumes removed.
func Recover(ctx context.Context, d sandbox.Docker, recorded func(key string) bool) ([]string, error) {
	var gone []string
	seen := map[string]bool{}
	for _, k := range prepKinds {
		ids, err := listed(ctx, d, k[0], labelOf(LabelPrep), "label="+LabelPrep)
		if err != nil {
			return gone, err
		}
		for _, id := range ids {
			if !runID.MatchString(id) || seen[id] {
				continue
			}
			seen[id] = true
			if err := cleanup(ctx, d, id); err != nil {
				return gone, err
			}
			gone = append(gone, "run "+id)
		}
	}
	vols, err := listed(ctx, d, []string{"volume", "ls"}, "{{.Name}}/"+labelOf(LabelDeps), "label="+LabelDeps)
	for _, v := range vols {
		vol, key, _ := strings.Cut(v, "/")
		if len(key) != 64 || !strings.HasPrefix(vol, "uw-deps-") || !strings.HasSuffix(vol, "-"+key[:12]) || recorded(key) {
			continue
		}
		if r, err := d.Run(ctx, nil, "volume", "rm", vol); err != nil {
			return gone, errors.New("prep: the unfinished cache volume " + vol + " was not removed: " + strings.TrimSpace(r.Stderr))
		}
		gone = append(gone, "volume "+vol)
	}
	return gone, err
}
