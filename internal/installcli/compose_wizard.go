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
	flags, err := codeFlags(hash, expires)
	if err != nil {
		return "", err
	}
	if refusal != "" {
		if !slices.Contains(wizard.Refusals, refusal) {
			return "", errors.New("the refusal is not one of the installer")
		}
		flags = append(flags, "      - --wizard-refusal="+refusal)
	}
	return composeServer(m, flags)
}

// codeFlags are the server's flags of a setup code: none for an empty hash.
func codeFlags(hash string, expires time.Time) ([]string, error) {
	if hash == "" {
		return []string{}, nil
	}
	if !codeHashPattern.MatchString(hash) || expires.IsZero() {
		return nil, errors.New("the setup code's hash or expiry is not well formed")
	}
	return []string{"      - --wizard-code-sha256=" + hash, "      - --wizard-code-expires=" + expires.UTC().Format(time.RFC3339)}, nil
}

// composePage renders the composition with the console's page: the same server, told that no installer waits, with the
// setup code that creates the first account when hash is not empty.
func composePage(m Images, hash string, expires time.Time) (string, error) {
	flags, err := codeFlags(hash, expires)
	if err != nil {
		return "", err
	}
	return composeServer(m, append([]string{"      - --wizard-start"}, flags...))
}

// composeServer renders the server with no project, with flags and the connected providers.
func composeServer(m Images, flags []string) (string, error) {
	if m.Console == "" || !consolePattern.MatchString(m.Console) || !socketPattern.MatchString(m.ConsoleDir) {
		return "", errors.New("the console bundle is not a build with a plain absolute place")
	}
	if m.Providers != "" {
		if _, err := wizard.ParseProviders(m.Providers); err != nil {
			return "", err
		}
		flags = append(flags, "      - --wizard-providers="+m.Providers)
	}
	return render(m, "", nil, flags)
}
