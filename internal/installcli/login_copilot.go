package installcli

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// copilotSignIn signs a slot in: the token is pasted into the volume as a candidate, the short
// question proves it, and only then it takes the old one's place. s names this release's images.
func copilotSignIn(ctx context.Context, std IO, env Env, slot int, s Session, ask copilotAsk) error {
	line := loginLine(copilotVendor.Name, slot)
	if env.Terminal == nil || env.Attach == nil || !env.Terminal() {
		return errors.New("login needs a terminal: the token is pasted there; run " + line + " in a terminal window")
	}
	words, spanish := copilotEnglish, strings.HasPrefix(strings.ToLower(env.Locale), "es")
	if spanish {
		words = copilotSpanish
	}
	volume := copilotVendor.inSlot(slot).Volume
	if err := prepareIfAbsent(ctx, env, volume); err != nil {
		return err
	}
	held, day, err := copilotState(ctx, env, slot)
	if err != nil {
		return err
	}
	for _, l := range []string{words.Notice, words.HowTo, words.Plan} {
		fmt.Fprintln(std.Stdout, l)
	}
	mode, prompt := "none", words.Paste
	switch held {
	case copilotOurs:
		mode, prompt = "ours", words.Keep
	case copilotOther:
		mode, prompt = "other", fmt.Sprintf(words.Other, day)
	}
	for {
		answered, again, err := copilotTry(ctx, std, env, slot, s, ask, words, spanish, mode, prompt)
		if err != nil {
			return err
		}
		if !again {
			fmt.Fprintf(std.Stdout, words.Connected+newline, answered)
			return nil
		}
	}
}
