package openimage

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	dataSet = regexp.MustCompile(` with data set (#[0-9]+|".*")$`)                          // PHPUnit
	rowed   = []string{".py", ".java", ".kt", ".cs", ".php"}                                // where one case has rows
	wordy   = []string{".rb", ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts"} // titles are words
)

func plain(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.TrimSuffix(s, "()"), "::", "."), "#", ".")
}

// unrowed is the title without its row, unless the asked name names a row.
func unrowed(title, name string) string {
	if !strings.Contains(name, " with data set ") {
		title = dataSet.ReplaceAllString(title, "")
	}
	if !strings.ContainsAny(name, "[(") {
		title = parameters.ReplaceAllString(title, "$1")
	}
	return title
}

func ends(s, want, after string) bool {
	before, in := strings.CutSuffix(s, want)
	return in && (before == "" || strings.ContainsRune(after, rune(before[len(before)-1])))
}

// couldBe is the widest reading of a name, for every language: any row, separator and class.
func couldBe(c Case, file, name string) bool {
	wide := func(s string) string {
		return plain(strings.ReplaceAll(unrowed(specNumber.ReplaceAllString(s, ""), name), " > ", " "))
	}
	want, title, ext := wide(name), wide(c.Name), filepath.Ext(file)
	if len(want) > len(title) && ends(plain(c.Class)+"."+title, want, ". /") {
		return true
	}
	if (ext == ".rb" || slices.Contains(rowed, ext)) && !strings.Contains(want, " ") {
		want = want[strings.LastIndex(want, ".")+1:]
	}
	return ends(title, want, ". /")
}

// titled is the strict reading: the name of the case as its language writes it, and whether the asked name fits it.
func titled(c Case, file, name string) (string, bool) {
	want, ext, title := name, filepath.Ext(file), c.Name
	words := slices.Contains(wordy, ext)
	if ext == ".rb" {
		title = specNumber.ReplaceAllString(title, "")
	}
	if slices.Contains(rowed, ext) {
		title = unrowed(title, name)
	}
	if !words {
		want, title = plain(want), plain(title)
	}
	before, in := strings.CutSuffix(title, want)
	switch {
	case title == want:
		return title, true
	case !words && len(want) > len(title) && ends(plain(c.Class)+"."+title, want, ". /"):
		return title, true
	case strings.Contains(title, " > "): // Vitest; its name filter joins the parts with a space
		return title, strings.ReplaceAll(title, " > ", " ") == want || in && strings.HasSuffix(before, " > ")
	case !in:
		return title, false
	case strings.HasSuffix(before, " "): // Jest, Mocha and RSpec join the words of the groups and of the case so
		return title, words || ext == "" || strings.Contains(want, " ")
	}
	return title, !words && strings.HasSuffix(before, ".") && !strings.Contains(before, " ") || ext == ".go" && strings.HasSuffix(before, "/")
}
