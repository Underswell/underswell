package installcli

import (
	"context"
	"errors"
	"fmt"
)

// copilotTry is one paste and its question. again: the token was not accepted, ask for another.
// The candidate is gone when it returns, unless it took the token's place.
func copilotTry(ctx context.Context, std IO, env Env, slot int, s Session, ask copilotAsk, words copilotWords, spanish bool, mode, prompt string) (string, bool, error) {
	volume, candidate := copilotVendor.inSlot(slot).Volume, randomHex(8)
	placed := false
	defer func() {
		if !placed {
			dropCopilot(ctx, env, volume, candidate)
		}
	}()
	unchanged := errors.New("the sign-in ended: " + words.Unchanged)
	code, err := env.Attach(ctx, copilotContainer(env, volume, false, true, copilotPasteScript, mode, candidate, prompt, words.NotToken))
	switch {
	case err != nil:
		return "", false, fmt.Errorf("docker could not be run: %w", err)
	case ctx.Err() != nil || code == 5:
		return "", false, unchanged
	case code != 0 && code != 3 && code != 4:
		return "", false, fmt.Errorf("the token could not be written (exit %d): %s", code, words.Unchanged)
	}
	fmt.Fprintln(std.Stdout, words.Question)
	answered, why, err := ask(ctx, "token."+candidate)
	if err != nil {
		return "", false, fmt.Errorf("%w: %s", err, words.Unchanged)
	}
	if ctx.Err() != nil {
		return "", false, unchanged
	}
	if why != nil {
		sentence := why.En
		if spanish {
			sentence = why.Es
		}
		if why.Kind == "signin" || why.Kind == "permission" {
			fmt.Fprintln(std.Stdout, sentence)
			return "", true, nil
		}
		return "", false, errors.New(sentence + " (" + words.Unchanged + ")")
	}
	if err := commitCopilot(ctx, env, slot, candidate, s); err != nil {
		return "", false, err
	}
	placed = true
	return answered, false, nil
}
