package installcli

import (
	"errors"
	"regexp"
	"slices"
	"time"

	"underswell/internal/wizard"
)

var codeHashPattern = regexp.MustCompile("^[0-9a-f]{64}$")

// composeWizard renders the composition with the setup wizard's application: the server with no project. hash and
// expires are both set or hash is empty; refusal is empty or a code of wizard.Refusals.
func composeWizard(m Images, hash string, expires time.Time, refusal string) (string, error) {
	if m.Console == "" || !consolePattern.MatchString(m.Console) || !socketPattern.MatchString(m.ConsoleDir) {
		return "", errors.New("the console bundle is not a build with a plain absolute place")
	}
	flags := []string{}
	if hash != "" {
		if !codeHashPattern.MatchString(hash) || expires.IsZero() {
			return "", errors.New("the setup code's hash or expiry is not well formed")
		}
		flags = append(flags, "      - --wizard-code-sha256="+hash,
			"      - --wizard-code-expires="+expires.UTC().Format(time.RFC3339))
	}
	if refusal != "" {
		if !slices.Contains(wizard.Refusals, refusal) {
			return "", errors.New("the refusal is not one of the installer")
		}
		flags = append(flags, "      - --wizard-refusal="+refusal)
	}
	return render(m, "", nil, flags)
}
