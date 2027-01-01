package opencoderun

import (
	"slices"
	"strings"
)

// The stderr lines of a turn's setup beside those of SetupScript: what the CLI was pointed at.
const (
	MarkerCatalog = "uw: opencode catalog: "
	MarkerPaths   = "uw: opencode paths: "
)

// TurnEnv is Env with the configuration and the catalog of this turn.
func TurnEnv() []string {
	env := Env()
	env[0] = "OPENCODE_CONFIG=" + TurnConfigPath
	env[1] = "OPENCODE_MODELS_PATH=" + TurnCatalogPath
	return env
}

// TurnScript writes the turn's two files for model and records them after SetupScript.
func TurnScript(model string, open bool) (string, error) {
	fixed := Config
	if open {
		fixed = OpenConfig
	}
	config, err := fixed(model)
	if err != nil {
		return "", err
	}
	catalog, err := TurnCatalog(model)
	if err != nil {
		return "", err
	}
	eol := string(rune(10))
	file := func(path string, b []byte) string {
		return "cat > " + path + " <<'UW_FILE_EOF'" + eol + string(b) + "UW_FILE_EOF" + eol
	}
	return "mkdir -p " + TurnDir + eol + file(TurnConfigPath, config) + file(TurnCatalogPath, catalog) + SetupScript() +
		"printf '" + MarkerCatalog + "%s" + nl + "' " + q("$(tr -d "+sq(nl)+` < "$OPENCODE_MODELS_PATH")`) + " >&2" + eol +
		"printf '" + MarkerPaths + "%s" + nl + "' " + q("$OPENCODE_CONFIG $OPENCODE_MODELS_PATH") + " >&2" + eol, nil
}

// CheckTurnSetup is CheckSetup for the model the turn asked for: its name, its address and the paths.
func CheckTurnSetup(stderr, model string, open bool) (map[string]any, string) {
	fixed := Config
	if open {
		fixed = OpenConfig
	}
	payload, problem := checkSetup(stderr, model, fixed)
	problems := []string{}
	if problem != "" {
		problems = append(problems, problem)
	}
	one := func(marker string) string {
		var found []string
		for _, line := range strings.Split(stderr, string(rune(10))) {
			if v, ok := strings.CutPrefix(line, marker); ok {
				found = append(found, v)
			}
		}
		if len(found) != 1 {
			return ""
		}
		return found[0]
	}
	if err := CheckTurnCatalog([]byte(one(MarkerCatalog)), model); err != nil {
		problems = append(problems, err.Error())
	}
	paths := strings.Fields(one(MarkerPaths))
	payload["paths"] = paths
	if !slices.Equal(paths, []string{TurnConfigPath, TurnCatalogPath}) {
		problems = append(problems, "the CLI was not pointed at this turn's files")
	}
	return payload, strings.Join(problems, "; ")
}
