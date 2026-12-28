package prep

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"underswell/internal/proxy"
	"underswell/internal/sandbox"
)

// Prepare runs one preparation: a new generation of the cache volume, and the run's allowlist and inputs volumes,
// filled offline; the internal network with the deps proxy; uw-prep with the recipe's bundle on standard input, within
// the run's bound; the proxy's decisions; then the finished cache read offline and read-only for its entries and
// digests. The run's objects are always removed, the cache volume too unless the preparation succeeded, and a panic
// after the create removes it too. A cancelled run keeps its cause. A recipe that fails is a failure naming its exit
// code and the denied hosts.
func Prepare(ctx context.Context, d sandbox.Docker, r Run) (o Outcome, err error) {
	key, vol, err := r.check()
	if err != nil {
		return o, err
	}
	o.Key, o.Volume = key, vol
	allow, err := proxy.DepsAllowlist(r.Recipe.Hosts)
	if err != nil {
		return o, err
	}
	created, finished := false, false
	defer func() {
		if cerr := cleanup(ctx, d, r.ID); cerr != nil {
			err = errors.Join(err, cerr) // a failed cleanup is kept next to the error of the run, so that no caller reads the run's error alone
		}
		if created && (err != nil || !finished) {
			err = errors.Join(err, removeCreated(ctx, d, vol))
		}
		if err != nil && ctx.Err() != nil && !errors.Is(err, ctx.Err()) {
			err = errors.Join(err, ctx.Err())
		}
	}()
	setup, err := setupTar(allow, r.In.Files, r.Data)
	if err != nil {
		return o, err
	}
	steps := [][]string{{"volume", "create", r.label(), r.allow()}, {"volume", "create", r.label(), r.inputs()},
		append(append([]string{"volume", "create"}, r.cacheLabelArgs(key)...), vol), r.setupArgs(vol)}
	for i, a := range append(steps, r.netArgs()...) {
		var in io.Reader
		if i == 3 {
			in = bytes.NewReader(setup)
		}
		if res, err := d.Run(ctx, in, a...); err != nil {
			return o, errors.New("prep: docker " + strings.Join(a[:2], " ") + " failed: " + strings.TrimSpace(res.Stderr))
		}
		if i == 2 {
			created = true
		}
	}
	b := r.Recipe.Bundle(r.Secrets, r.Pairs)
	b.Keep, b.Drop = r.Recipe.Keep, r.Recipe.Drop
	raw, err := json.Marshal(b)
	if err != nil {
		return o, err
	}
	start := time.Now()
	pctx, cancel := context.WithTimeout(ctx, r.Timeout)
	c, err := d.RunCapped(pctx, bytes.NewReader(raw), outCap, r.prepareArgs(vol)...)
	cancel()
	o.Seconds, o.Exit, o.Stdout, o.Stderr = time.Since(start).Seconds(), c.ExitCode, string(c.Stdout), string(c.Stderr)
	if err != nil {
		err = errors.New("prep: the preparation did not run within " + r.Timeout.String() + ": " + err.Error())
		if cerr := r.clean(&o); cerr != nil { // what a run cut short printed is quoted too, so it is redacted too
			err = errors.Join(err, cerr)
		}
		return o, err
	}
	if err = r.clean(&o); err != nil {
		return o, err
	}
	err = r.after(ctx, d, vol, &o)
	finished = true
	return o, err
}
