package prep

import (
	"slices"
	"strings"
)

// gradleHint follows a Gradle quote that shows one of missingMarks: which files the preparation gave the build.
const gradleHint = "a preparation gives Gradle its build files, buildSrc/ and build-logic/, the .properties files beside a settings or build script and the text files a script names by a literal path, not every file of the project; it does not add local.properties or files that look like secrets, nor data files past 1 MiB each, 8 MiB in all or 64 by either of those two ways"

var missingMarks = []string{"has no value available", "FileNotFoundException", "NoSuchFileException", "No such file", "does not exist"}

// buildSays is what a diagnostic quotes of the output of a failed recipe: the error lines in the form of the build tool
// of the plan, and the last lines of the output when the tool has no form or its form gives nothing. The quote is
// redacted by hider, when there is one, before the Gradle sentence is chosen; both together are bounded.
func buildSays(tool, out string, hider *Redactor) string {
	lines := strings.Split(strings.TrimSpace(out), nl)
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " "+string(rune(13)))
	}
	var said []string
	switch tool {
	case "gradle":
		said = gradleSays(lines)
	case "maven":
		said = mavenSays(lines)
	case "dotnet":
		said = dotnetSays(lines)
	}
	head := "; the build tool says: "
	if len(said) == 0 {
		lines = slices.DeleteFunc(lines, func(l string) bool { return l == "" })
		head, said = "; its last output lines: ", lines[max(len(lines)-tailLines, 0):]
	}
	text := bounded(said)
	if hider != nil {
		text = cutAt(string(hider.Redact([]byte(text))), quoteBytes)
	}
	if tool == "gradle" && slices.ContainsFunc(missingMarks, func(m string) bool { return strings.Contains(text, m) }) {
		text = cutAt(text, quoteBytes-len("; "+gradleHint)) + "; " + gradleHint
	}
	return head + text
}

// bounded joins the lines of a quote: 300 bytes a line and 2000 in all.
func bounded(lines []string) string {
	cut := make([]string, len(lines))
	for i, l := range lines {
		cut[i] = cutAt(l, lineBytes)
	}
	return cutAt(strings.Join(cut, " | "), quoteBytes)
}
