package sandbox

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ErrWouldNotRead is a change that was not read whole. What would land is then not known, and must be asked.
var ErrWouldNotRead = errors.New("what would land was not read whole")

// readWould runs one reader over the attempt's landing volume and gives its stream only when it ended well and nothing
// was cut. The volume must carry the attempt's label, so Docker never creates one. Every read has its own container
// name, and Docker removes the container when it ends. The reason of an error never quotes the output.
func (e *Engine) readWould(ctx context.Context, req ReviewRequest) ([]byte, error) {
	no := func(why string, a ...any) ([]byte, error) {
		return nil, fmt.Errorf("%w: "+why, append([]any{ErrWouldNotRead}, a...)...)
	}
	args, err := WouldArgs(ReviewSpec{Attempt: req.Attempt, Instance: req.Instance, Image: e.Image, Base: req.Base, Final: req.Final}, e.Checker)
	if err != nil {
		return no("%v", err)
	}
	limited, cancel := context.WithTimeout(ctx, WouldTimeout)
	defer cancel()
	if err := e.requireLabel(limited, LandingVolume(req.Attempt), LabelLanding, req.Attempt); err != nil {
		return no("%v", err)
	}
	dir, err := os.MkdirTemp("", "uw-would-")
	if err != nil {
		return no("%v", err)
	}
	defer os.RemoveAll(dir)
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		return no("%v", err)
	}
	for i, a := range args {
		if strings.HasPrefix(a, "--name=") {
			args[i] = a + "-" + hex.EncodeToString(random[:])
		}
	}
	cid := filepath.Join(dir, "cid")
	out, runErr := e.Docker.RunCapped(limited, nil, WouldOutputCap, slices.Insert(args, 1, "--cidfile="+cid)...)
	if runErr != nil || out.ExitCode != 0 {
		e.removeWould(ctx, req.Attempt, cid)
	}
	switch {
	case runErr != nil:
		return no("the reader did not end: %v", runErr)
	case out.ExitCode != 0:
		return no("the reader ended with %d", out.ExitCode)
	case out.StdoutTotal > WouldOutputCap:
		return no("more than %d bytes", WouldOutputCap)
	}
	return out.Stdout, nil
}
