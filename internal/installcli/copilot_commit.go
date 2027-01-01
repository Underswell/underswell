package installcli

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"time"
)

// randomHex is 2n random characters.
func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// dropCopilot deletes a login's candidate, also after ctx ended. One it cannot delete is deleted
// by a later login.
func dropCopilot(ctx context.Context, env Env, volume, candidate string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), readLimit)
	defer cancel()
	_, _ = env.Runner.Run(ctx, copilotContainer(env, volume, false, false, copilotDropScript, candidate))
}

// commitCopilot puts a checked candidate in the token's place: under the switch's lock the token,
// then the new mark, then the record. A held lock changes nothing.
func commitCopilot(ctx context.Context, env Env, slot int, candidate string, s Session) error {
	unlock, err := holdSwitch(env)
	if err != nil {
		return err
	}
	defer unlock()
	s.Mark, s.Usable, s.Checked = randomHex(16), true, time.Now().UTC().Format(time.RFC3339)
	if err := s.Check(); err != nil {
		return err
	}
	ctx = context.WithoutCancel(ctx) // an interrupt does not cut the exchange
	if _, err := must(ctx, env.Runner, "put the Copilot token in place",
		copilotContainer(env, copilotVendor.inSlot(slot).Volume, false, false, copilotCommitScript, candidate, s.Mark)); err != nil {
		return err
	}
	return saveSession(env.StateDir, s, slot)
}
