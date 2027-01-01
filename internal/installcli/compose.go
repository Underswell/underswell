package installcli

import (
	_ "embed"
	"errors"
	"regexp"
	"slices"
	"strings"

	"underswell/internal/models"
)

//go:embed compose.yaml
var composeText string

// The fixed places inside the application image, and the runtime the server starts with.
const (
	secretsDir = "/srv/underswell/.config/underswell/secrets-production"
	backupsDir = "/srv/underswell/landing-backups"
	// sourcesDir holds the package sources' credential files, one per source.
	sourcesDir = "/srv/underswell/.config/underswell/package-sources"
	// machinesDir holds the file of the machines' records, in the volume recordVolume.
	recordVolume = "uw-machines"
	machinesDir  = "/srv/underswell/.config/underswell/machines"
	runtime      = "codex"
	// toolPinsTarget is where the installation's toolchain overlay is mounted, read-only, in the application.
	toolPinsTarget = "/srv/underswell/.config/underswell/toolchain-pins.tsv"
)

var (
	socketPattern = regexp.MustCompile("^/[A-Za-z0-9._/-]+$")
	placeholder   = regexp.MustCompile("@[A-Z_]+@")
)

// unitModel is the server's --model per runtime: the model a task runs on when no assignment
// revision binds it. It is production's model for that runtime; without the flag the server would
// take its runtime's first model, gpt-6-luna on codex.
var unitModel = map[string]string{"codex": "gpt-6.1-sol", "claude": "claude-sonnet-5-5", "opencode": models.OpenCodeLadder()[0],
	"copilot": models.CopilotLadder()[0]}

// Compose renders the embedded composition without its comment lines: the same inputs give the same bytes. The server's
// default image slot (--sandbox-image) is the table's uw-core image by digest, the same one it is given as
// --core-image; the sandbox entry is not read here. With no project the application service is left out; with one it
// carries the server's flags, and the lines between an extra-begin and an extra-end mark only when a second provider is
// connected; those between a console-begin and a console-end mark only with a console record (the read-only mount of
// the placed bundle and the server's two flags).
func Compose(m Images, socket string, project *Registration) (string, error) {
	return render(m, socket, project, nil)
}

// render is Compose; with wizard set (and no project) it has the setup wizard's application, and wizard holds its
// optional flag lines.
func render(m Images, socket string, project *Registration, wizard []string) (string, error) {
	if err := m.Check(); err != nil {
		return "", err
	}
	pairs := []string{"@NET_IMAGE@", m.Net, "@DB_IMAGE@", m.DB, "@PORT@", m.consolePort()}
	if project != nil {
		if err := project.Check(); err != nil {
			return "", err
		}
		if !socketPattern.MatchString(socket) {
			return "", errors.New("the daemon socket is not a plain absolute path")
		}
		model, known := unitModel[m.primary().Name]
		if !known {
			return "", errors.New("no model is named for the runtime " + m.primary().Name)
		}
		pairs = append(pairs,
			"@APP_IMAGE@", m.App, "@SOCKET@", socket, "@SECRETS@", secretsDir, "@BACKUPS@", backupsDir, "@SOURCES@", sourcesDir, "@MACHINES@", machinesDir,
			"@PROJECT@", project.Name, "@PROJECT_VOLUME@", project.Volume(), "@PROJECT_REF@", project.Ref, "@FOLDER@", project.Folder, "@FOLDER@", project.Folder,
			"@PROJECT_COMMIT@", project.BaseCommit, "@OPEN@", project.Open, "@RUNTIME@", m.primary().Name, "@MODEL@", model, "@SANDBOX_IMAGE@", m.serverSandbox(),
			"@IDENTITY_IMAGE@", m.primary().Identity, "@PROXY_IMAGE@", m.primary().Proxy)
		pairs = append(pairs, limitPairs(m.Limits)...)
		for _, name := range strings.FieldsFunc(m.Providers, func(r rune) bool { return r == ',' }) {
			if providerNamed(name).Name == "" {
				return "", errors.New("a signed-in provider is not known")
			}
		}
		pairs = append(pairs, "@SIGNED_IN@", m.Providers)
		if m.Console != "" && (!consolePattern.MatchString(m.Console) || !socketPattern.MatchString(m.ConsoleDir)) {
			return "", errors.New("the console bundle is not a build with a plain absolute place")
		}
		pairs = append(pairs, "@CONSOLE_DIR@", m.ConsoleDir, "@CONSOLE_DIGEST@", m.Console)
		if m.Pins != "" && !socketPattern.MatchString(m.Pins) {
			return "", errors.New("the toolchain overlay's place is not a plain absolute path")
		}
		pairs = append(pairs, "@PINS_FILE@", m.Pins, "@PINS_TARGET@", toolPinsTarget, "@CORE_IMAGE@", m.Core, "@DEPS_PROXY_IMAGE@", m.DepsProxy)
	}
	if wizard != nil {
		pairs = append(pairs, "@APP_IMAGE@", m.App, "@SECRETS@", secretsDir, "@CONSOLE_DIR@", m.ConsoleDir, "@CONSOLE_DIGEST@", m.Console)
	}
	var kept []string
	inWizard := false
	inApp, inLimits, inConsole, inPins, inOpen := false, false, false, false, false
	extraAt := 0
	inQuiet, inSigned := false, false
	for _, line := range strings.Split(composeText, newline) {
		switch mark := strings.TrimSpace(line); mark {
		case "# app-begin", "# app-end":
			inApp = mark == "# app-begin"
		case "# extra-begin":
			extraAt = len(kept)
		case "# extra-end": // the block, once for each runtime beside the primary
			block := slices.Clone(kept[extraAt:])
			kept = kept[:extraAt]
			for _, x := range m.extras() {
				each := strings.NewReplacer("@EXTRA_RUNTIME@", x.Name, "@EXTRA_IDENTITY@", x.Identity, "@EXTRA_PROXY@", x.Proxy)
				for _, line := range block {
					kept = append(kept, each.Replace(line))
				}
			}
		case "# signed-begin", "# signed-end":
			inSigned = mark == "# signed-begin"
		case "# open-begin", "# open-end":
			inOpen = mark == "# open-begin"
		case "# quiet-begin", "# quiet-end":
			inQuiet = mark == "# quiet-begin"
		case "# console-begin", "# console-end":
			inConsole = mark == "# console-begin"
		case "# wizard-end":
			inWizard = false
		case "# wizard-flags":
			if wizard != nil {
				kept = append(kept, wizard...)
			}
		case "# limits-end":
			inLimits = false
		case "# pins-end":
			inPins = false
		default:
			comment := strings.HasPrefix(mark, "#")
			inWizard = inWizard || strings.HasPrefix(mark, "# wizard-begin")
			inLimits = inLimits || strings.HasPrefix(mark, "# limits-begin")
			inPins = inPins || strings.HasPrefix(mark, "# pins-begin")
			if !comment && (!inWizard || wizard != nil) && (!inApp || project != nil) && (!inLimits || m.Limits != "") && (!inConsole || m.Console != "") && (!inPins || m.Pins != "") && (!inOpen || project != nil && project.Open != "") && (!inQuiet || m.Quiet) && (!inSigned || m.SessionsRead) {
				kept = append(kept, line)
			}
		}
	}
	// The template is checked, not the rendered text: a value such as a folder may look like a placeholder.
	template := strings.Join(kept, newline)
	filled := map[string]bool{}
	for i := 0; i < len(pairs); i += 2 {
		filled[pairs[i]] = true
	}
	for _, name := range placeholder.FindAllString(template, -1) {
		if !filled[name] {
			return "", errors.New("the composition has a placeholder left")
		}
	}
	return strings.NewReplacer(pairs...).Replace(template), nil
}
