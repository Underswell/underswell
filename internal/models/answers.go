package models

import (
	"regexp"
	"strings"
)

// copilotAuto is the name by which Copilot chooses the model itself.
const copilotAuto = "copilot/auto"

// CopilotLadder is the Copilot runtime's ordered defaults: the automatic choice alone.
func CopilotLadder() []string { return []string{copilotAuto} }

var copilotAnswer = regexp.MustCompile(`^copilot/[a-z0-9][a-z0-9.-]{0,63}$`)

// Answers says whether the model that answered is the one that was asked: the same name, or, for
// Copilot's automatic choice only, any full Copilot name. Every comparison of the two calls it.
func Answers(runtime, asked, answered string) bool {
	if asked == answered {
		return true
	}
	return runtime == "copilot" && asked == copilotAuto && copilotAnswer.MatchString(answered) &&
		!strings.HasSuffix(answered, "/auto")
}
