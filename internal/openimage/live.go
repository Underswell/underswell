package openimage

// What a job's lines say of the model while it works: its own messages and the command it runs, one line each.
// Only the job's log has them.

import (
	"regexp"
	"strings"
)

// SaysLine and RunsLine begin the job's lines of a message and of a command.
const (
	SaysLine = "agent says: "
	RunsLine = "agent runs: "

	saysMax, runsMax = 300, 200
)

// The values that are hidden: after a name with PASSWORD, TOKEN, SECRET or KEY and = or :, after such a flag and
// a space, after "Bearer", and a password inside an address.
const secretName = `[\w.-]*(?:password|passwd|token|secret|key)[\w.-]*`
const secretValue = `(?:"[^"]*"|'[^']*'|[^\s;&|"']+)`

var secrets = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(` + secretName + `["']?\s*[=:]\s*)` + secretValue),
	regexp.MustCompile(`(?i)((?:^|\s)--?` + secretName + `\s+)` + secretValue),
	regexp.MustCompile(`(?i)(bearer\s+)` + secretValue),
	regexp.MustCompile(`(://[^/\s:@]+:)[^/\s@]+(@)`),
}

func hide(text string) string {
	for _, r := range secrets[:3] {
		text = r.ReplaceAllString(text, "${1}***")
	}
	return secrets[3].ReplaceAllString(text, "${1}***${2}")
}

func cut(text string, limit int) string {
	if r := []rune(text); len(r) > limit {
		return string(r[:limit]) + "..."
	}
	return text
}

// Said is a message of the model as one line.
func Said(text string) string { return cut(hide(strings.Join(strings.Fields(text), " ")), saysMax) }

// Ran is a command as one line. What a here-document writes is not part of it, and a command on the files of
// /uw/secrets is not shown at all: it can write their content.
func Ran(command string) string {
	if strings.Contains(command, "uw/secrets") {
		return "(a command on /uw/secrets, not shown)"
	}
	if i := strings.Index(command, "<<"); i >= 0 {
		if end := strings.IndexByte(command[i:], '\n'); end >= 0 {
			command = command[:i+end] + " ..."
		}
	}
	lines := []string{}
	for _, line := range strings.Split(command, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return cut(hide(strings.Join(lines, "; ")), runsMax)
}
