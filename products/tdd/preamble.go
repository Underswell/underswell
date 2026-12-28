package tdd

import (
	"fmt"

	"underswell/internal/product"
)

// MaxPreambleBytes bounds a phase preamble: with an instruction of at most 4096 bytes the prompt
// stays well under the engine's 16 KiB.
const MaxPreambleBytes = 4096

// PreambleFor is the Prompt of the TDD brief: the fixed text the engine puts before the task's
// instruction. It tells the phase's agent its phase, what the phase must leave and that its work is
// recorded only by the commit tool on top of its base commit. It is built from the facts alone: the
// step, the base commit and the task's input as decode reads it.
func PreambleFor(decode func([]byte) (Input, error)) func(product.BriefFacts) (string, error) {
	return preambleFrom(decode, Preamble)
}

// preambleFrom is PreambleFor with the text render writes.
func preambleFrom(decode func([]byte) (Input, error), render func(Phase, string, Input) string) func(product.BriefFacts) (string, error) {
	return func(f product.BriefFacts) (string, error) {
		if f.Step < 1 || f.Step > len(phases) {
			return "", fmt.Errorf("the phase preamble: the TDD workflow has no step %d", f.Step)
		}
		if f.Input == nil {
			return "", fmt.Errorf("the phase preamble: the task has no input")
		}
		in, err := decode(f.Input)
		if err != nil {
			return "", err
		}
		text := render(phases[f.Step-1], f.BaseCommit, in)
		if len(text) > MaxPreambleBytes {
			return "", fmt.Errorf("the phase preamble has %d bytes, over %d", len(text), MaxPreambleBytes)
		}
		return text, nil
	}
}
