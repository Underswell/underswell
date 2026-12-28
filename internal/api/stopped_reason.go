package api

import (
	"regexp"
	"strconv"

	"underswell/internal/toolchain"
)

// hiddenReason stands for every stored reason but the sentences built below. It promises no log entry.
const hiddenReason = "stopped; the reason is not shown here"

// refusedCreate and refusedChange are the text around a toolchain refusal of an entry's create.
const (
	refusedCreate = "engine: the task's product input is refused: engine: resolution-refused: "
	refusedChange = "; change the file and line it names"
)

// laterForms are the only places a refusal of a later Node manager names: the manager, its file under a directory of
// plain names, and the line.
var laterForms = []struct {
	name string
	at   *regexp.Regexp
}{
	{"pnpm", laterAt("a pnpm project", "package[.]json|pnpm-lock[.]yaml|pnpm-workspace[.]yaml")},
	{"Yarn", laterAt("a Yarn project", "package[.]json|yarn[.]lock")},
}

// laterAt is the closed pattern of the start of a refusal.
func laterAt(what, files string) *regexp.Regexp {
	return regexp.MustCompile("^" + refusedCreate + what + " [(]((?:[A-Za-z0-9_.-]{1,64}/){0,8}(?:" + files + ")):([0-9]{1,7})[)]: ")
}

// publicReason is what the lanes answer says of a stored reason, historical rows included: a stored text is answered
// only when it is exactly the sentence this release builds from the file and line it names; anything else is
// hiddenReason.
func publicReason(stored string) string {
	for _, f := range laterForms {
		p := f.at.FindStringSubmatch(stored)
		if p == nil {
			continue
		}
		line, err := strconv.Atoi(p[2])
		if err != nil {
			continue
		}
		if built := refusedCreate + toolchain.NodeLaterManager(f.name, p[1], line).Error() + refusedChange; built == stored {
			return built
		}
	}
	return hiddenReason
}
