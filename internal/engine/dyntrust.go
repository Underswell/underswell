package engine

import (
	"context"
	"errors"

	"underswell/internal/toolchain"
)

// errTrustRead is the one public text of a store that cannot be read: the detail goes to the server log only, never to
// a refusal, an evidence entry or a settlement reason.
var errTrustRead = errors.New("engine: the image trust settings could not be read")

// consult is toolchain.Consult of every image of the plan against the settings as they are now, and the one trust the
// task records (design addendum 3.4). The settings are read each time: nothing is kept between two attempts. A
// setting that cannot be read is an error, never a pass.
func (d *Dynamic) consult(ctx context.Context, pl DynPlan) (toolchain.Trust, error) {
	levels := map[string]string{}
	if d.Trust != nil {
		all, err := d.Trust.List(ctx)
		if err != nil {
			d.logf("the image trust settings could not be read: %v", err)
			return toolchain.Trust{}, errTrustRead
		}
		for _, s := range all {
			levels[s.Host] = s.Level
		}
	}
	var found []toolchain.Trust
	for _, img := range append([]toolchain.Image{pl.Base}, pl.Runtimes...) {
		t, err := toolchain.Consult(img, levels)
		if err != nil {
			return toolchain.Trust{}, err
		}
		found = append(found, t)
	}
	return toolchain.Strongest(found), nil
}
