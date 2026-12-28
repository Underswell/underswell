package server

import (
	"errors"

	"underswell/internal/sandbox"
)

const scratchRule = "<n>m or <n>g, whole MiB, 1g to 1024g"

// setScratch checks --sandbox-scratch-size: absent, no raw value and zero bytes, which the start rule reads as the
// default of 8 GiB (an absent flag is no opinion, section 5.3); present, <n>m or <n>g from 1g to 1024g by
// sandbox.CheckScratch. An error never quotes the value.
func (o *Options) setScratch(raw string) error {
	if raw == "" {
		return nil
	}
	n, err := sandbox.CheckScratch(raw)
	if err != nil {
		return errors.New("--sandbox-scratch-size: " + scratchRule)
	}
	o.ScratchRaw, o.ScratchBytes = raw, n
	return nil
}
