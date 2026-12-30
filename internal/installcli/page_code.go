package installcli

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"underswell/internal/wizard"
)

// newPageCode is a setup code for the console's page, with the hash and the expiry that its server is given. The code
// itself is only printed, by up.
func newPageCode(env Env) (code, hash string, expires time.Time, err error) {
	if code, err = wizard.NewCode(rand.Reader); err != nil {
		return "", "", time.Time{}, err
	}
	return code, wizard.HashHex(code), env.Now().UTC().Truncate(time.Second).Add(codeLife), nil
}

// keptCode is the hash and the expiry of the setup code of the page that exists, read from its arguments: a page that is
// started again keeps them, so the address that up printed stays good. No application, or one with no code, gives none.
func keptCode(ctx context.Context, env Env) (string, time.Time, error) {
	ctx, cancel := context.WithTimeout(ctx, readLimit)
	defer cancel()
	res, err := env.Runner.Run(ctx, docker("container", "inspect", "--format", "{{json .Args}}", appContainer))
	if err != nil {
		return "", time.Time{}, err
	}
	// Absent only when that is all the daemon says.
	if there, err := inspectPresence("container", appContainer, res); err != nil {
		return "", time.Time{}, fmt.Errorf("the setup code of the console's page could not be read: %w", err)
	} else if !there {
		return "", time.Time{}, nil
	}
	unread := errors.New("the arguments of the console's page are not understood")
	var args []string
	if json.Unmarshal([]byte(res.Stdout), &args) != nil || args == nil {
		return "", time.Time{}, unread
	}
	hash, until := "", ""
	for _, a := range args {
		if v, ok := strings.CutPrefix(a, "--wizard-code-sha256="); ok {
			hash = v
		}
		if v, ok := strings.CutPrefix(a, "--wizard-code-expires="); ok {
			until = v
		}
	}
	if hash == "" && until == "" {
		return "", time.Time{}, nil
	}
	expires, err := time.Parse(time.RFC3339, until)
	if err != nil || !codeHashPattern.MatchString(hash) {
		return "", time.Time{}, unread
	}
	return hash, expires, nil
}
