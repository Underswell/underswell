package opencoderun

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"underswell/internal/models"
)

// The stderr lines on which the identity records the CLI's setup before the CLI starts, each exactly
// once: the version, the effective configuration on one line, the models the CLI can resolve, and
// whether the key file is there.
const (
	MarkerVersion = "uw: opencode version: "
	MarkerConfig  = "uw: opencode effective configuration: "
	MarkerModels  = "uw: opencode models: "
	MarkerKey     = "uw: opencode key file: "
)

// SetupScript is the identity's setup before the CLI runs, in the CLI's working directory: it links
// the key file of the read-only session into the CLI's data path, then records the setup on stderr.
// Each command that fails refuses the start (exit 125). The key file is tested for presence only,
// never read, printed or copied.
func SetupScript() string {
	lines := []string{
		"mkdir -p " + q("$HOME/.local/share/opencode"),
		"ln -s " + KeyFile + " " + q("$HOME/.local/share/opencode/auth.json"),
		"v=$(opencode --version) || { echo 'uw: opencode --version failed' >&2; exit 125; }",
		"printf '" + MarkerVersion + "%s" + nl + "' " + q("$v") + " >&2",
		"opencode debug config > /tmp/out/oc-config.json || { echo 'uw: opencode debug config failed' >&2; exit 125; }",
		"printf '" + MarkerConfig + "%s" + nl + "' " + q("$(tr -d "+sq(nl)+" < /tmp/out/oc-config.json)") + " >&2",
		"opencode models > /tmp/out/oc-models.txt || { echo 'uw: opencode models failed' >&2; exit 125; }",
		"printf '" + MarkerModels + "%s" + nl + "' " + q("$(tr "+sq(nl)+" ' ' < /tmp/out/oc-models.txt)") + " >&2",
		"if [ -s " + KeyFile + " ]; then k=present; else k=absent; fi",
		"printf '" + MarkerKey + "%s" + nl + "' " + q("$k") + " >&2",
	}
	return strings.Join(lines, string(rune(10))) + string(rune(10))
}

// noOpenConfig is the line of an image built before the open mode.
const noOpenConfig = "uw: this OpenCode image has no open-mode configuration: build the image again (underswell login opencode)"

// OpenSetupScript is SetupScript behind a check that the image carries OpenConfigPath.
func OpenSetupScript() string {
	return "[ -f " + OpenConfigPath + " ] || { echo '" + noOpenConfig + "' >&2; exit 125; }" + string(rune(10)) + SetupScript()
}

// CheckOpenSetup is CheckSetup against the open configuration.
func CheckOpenSetup(stderr string) (map[string]any, string) {
	if slices.Contains(strings.Split(stderr, string(rune(10))), noOpenConfig) {
		return map[string]any{"open_configuration": "absent"}, strings.TrimPrefix(noOpenConfig, "uw: ")
	}
	return checkSetup(stderr, models.OpenCodeLadder()[0], OpenConfig)
}

// nl is the two characters that printf and tr read as a newline.
var nl = string(rune(92)) + "n"

func q(s string) string  { return string(rune(34)) + s + string(rune(34)) }
func sq(s string) string { return "'" + s + "'" }

// CheckSetup reads the setup lines of the identity's stderr. It returns the record's payload and a
// problem, "" when the setup is the fixed one: version PinnedVersion, the fixed configuration for the
// ladder's model, exactly the ladder as the models the CLI can resolve, and the key file present.
func CheckSetup(stderr string) (map[string]any, string) {
	return checkSetup(stderr, models.OpenCodeLadder()[0], Config)
}

func checkSetup(stderr, model string, fixed func(string) ([]byte, error)) (map[string]any, string) {
	found := map[string][]string{}
	for _, line := range strings.Split(stderr, string(rune(10))) {
		for _, m := range []string{MarkerVersion, MarkerConfig, MarkerModels, MarkerKey} {
			if v, ok := strings.CutPrefix(line, m); ok {
				found[m] = append(found[m], v)
			}
		}
	}
	payload := map[string]any{}
	var problems []string
	one := func(marker, name string) (string, bool) {
		if n := len(found[marker]); n != 1 {
			payload[name+"_recorded"] = n
			problems = append(problems, fmt.Sprintf("the identity recorded the %s %d times, want 1", name, n))
			return "", false
		}
		return found[marker][0], true
	}
	if v, ok := one(MarkerVersion, "version"); ok {
		payload["version"] = v
		if v != PinnedVersion {
			problems = append(problems, fmt.Sprintf("the CLI is version %q, the pin is %s", v, PinnedVersion))
		}
	}
	if v, ok := one(MarkerConfig, "configuration"); ok {
		if json.Valid([]byte(v)) {
			payload["configuration"] = json.RawMessage(v)
		} else {
			payload["configuration_unparsed"] = cut(v)
		}
		if err := checkEffective([]byte(v), model, fixed); err != nil {
			problems = append(problems, err.Error())
		}
	}
	if v, ok := one(MarkerModels, "models"); ok {
		list := strings.Fields(v)
		payload["models"] = list
		if !slices.Equal(list, []string{model}) {
			problems = append(problems, fmt.Sprintf("the CLI can resolve %q, want exactly %q", list, []string{model}))
		}
	}
	if v, ok := one(MarkerKey, "key file"); ok {
		payload["key_file"] = v
		if v != "present" {
			problems = append(problems, "the OpenCode key file is "+cut(v)+": the owner places it with scripts/opencode-login.sh")
		}
	}
	return payload, strings.Join(problems, "; ")
}
