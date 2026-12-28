package tdd

import (
	"encoding/json"
	"net/url"
	"strings"
)

// languageOf is the language of a task input: Go when the input names none.
func languageOf(in Input) string {
	var language string
	if json.Unmarshal(in.Language, &language) != nil || language == "" {
		return "go"
	}
	return language
}

// toolLanguage is the language of the observer command named tool: observer is Go, observer-<language>[-<build>] else.
func toolLanguage(tool string) string {
	rest, ok := strings.CutPrefix(tool, observerName+"-")
	if !ok {
		return "go"
	}
	language, _, _ := strings.Cut(rest, "-")
	return language
}

// ownName is the sentence that reads a profile's recorded test name back into the titles the test file holds: "Test",
// then its titles, escaped and joined by "/", each quoted on its own. A Go name is the function's own, so it needs
// none; nor does a name a report generated (parameters after "(" or "["), which no source holds. A decoded control byte
// is escaped again: it must not break the preamble's lines.
func ownName(language, required string) string {
	pkg := packageOf(required)
	rest, ok := strings.CutPrefix(required, pkg+".Test")
	if language == "go" || pkg == "" || !ok {
		return ""
	}
	// "Test-" and a title is a Vitest case outside every describe (caseName); elsewhere the "-" is a part of the name
	one, top := strings.CutPrefix(rest, "-")
	top = top && (language == "react" || language == "angular") && one != "" && !strings.Contains(one, "/")
	if top {
		rest = one
	}
	titles := strings.Split(rest, "/")
	for i, t := range titles {
		plain, err := url.PathUnescape(t)
		if err != nil {
			plain = t
		}
		if generatedName(language, plain) {
			return ""
		}
		titles[i] = "'" + noteText(plain) + "'"
	}
	if top {
		return " In the test files that name is the test " + titles[0] + ", outside every describe block."
	}
	return " In the test files that name reads " + strings.Join(titles, " > ") + " (outermost first)."
}

// generatedName reports whether title carries parameters a report added: the JVM, C# and Python reports write them
// after "(" or "["; a Vitest title and a Rust name are the source's own.
func generatedName(language, title string) bool {
	switch language {
	case "java", "kotlin", "csharp", "python":
		return strings.ContainsAny(title, "([")
	}
	return false
}
