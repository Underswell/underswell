package openjudge

import (
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"underswell/internal/openimage"
	"underswell/internal/openresult"
)

var colour = regexp.MustCompile(string(rune(27)) + "[[][0-9;]*m")

// notBuilt: the command ended by itself, no case passed or was skipped, each failed case is the file itself, and the
// output points at it. Folders said before the name must be those of the file, as far as both paths go.
//
// A project's own reporter may give the failed build names of its own, as "example.org/shop build", also more than one.
// Where the output has a compiler's or a runner's own words for a build that failed, a case is another one's only if it
// may have run: in Go by the names that the language gives, elsewhere when it is not the only one or a word of its name
// stands in the file (text).
func notBuilt(one openresult.Run, output, file, text string, cases []openimage.Case) bool {
	if one.Exit < 1 || one.Exit > 123 || one.Passed+one.Skipped > 0 {
		return false
	}
	file = filepath.ToSlash(file)
	base := path.Base(file)
	// A runner that cannot load a file reports it as a case named after it.
	stem := regexp.QuoteMeta(strings.TrimSuffix(base, path.Ext(base)))
	whole := regexp.MustCompile(`(^|[^[:alnum:]_])` + stem + `($|[^[:alnum:]_])`)
	// Two reporters of Go write a package that does not compile as a case of a fixed name.
	fixed := func(name string) bool {
		return name == "[build failed]" || name == "[setup failed]" || name == "TestMain" && len(cases) == 1
	}
	inGo := path.Ext(base) == ".go"
	mayHaveRun := func(c openimage.Case) bool {
		if inGo {
			return !goFailed.MatchString(output) || goName.MatchString(c.Name)
		}
		return !failedBuild.MatchString(output) || len(cases) != 1 || text == "" || named(c.Name, text)
	}
	other := func(c openimage.Case) bool {
		return c.Failed && mayHaveRun(c) && !whole.MatchString(c.Name) && !(inGo && fixed(c.Name))
	}
	if slices.ContainsFunc(cases, other) {
		return false
	}
	at := "(?:^|[^[:alnum:]_./-])([^\\s\"'`()<>{}=,;:|]*/)?" + regexp.QuoteMeta(base) + `(:[[]?|[(]|", line | on line )[0-9]`
	found := regexp.MustCompile(at).FindAllStringSubmatch(colour.ReplaceAllString(output, ""), -1)
	return slices.ContainsFunc(found, func(m []string) bool {
		said := strings.TrimLeft(path.Clean(m[1]+base), "./")
		return said == file || strings.HasSuffix(said, "/"+file) || strings.HasSuffix(file, "/"+said)
	})
}

// goName is a name that Go runs, also after its package and before a part of it.
var goName = regexp.MustCompile(`(^|[^[:alnum:]_])(Test|Example|Fuzz|Benchmark)([^a-z ]|$)`)

// goFailed is Go's own line of a package that it did not build or set up, also as an event of its -json.
var goFailed = regexp.MustCompile(`(?m)(^|"Output":")FAIL(\s+|\\t)\S+ \[(build|setup) failed\](\\n"|\s*$)`)

// failedBuild are the words of a failed build: Rust, Maven and javac, Gradle, C# and TypeScript.
var failedBuild = regexp.MustCompile(`could not compile|COMPILATION ERROR|Compilation failed|` +
	`:compile[A-Za-z]* FAILED|error (CS|TS)[0-9]{4}\b`)

var word = regexp.MustCompile(`[[:alnum:]_]+`)

// named says whether a word of a case's name stands in the text, but for those that a runner itself says.
func named(name, text string) bool {
	in := word.FindAllString(text, -1)
	return slices.ContainsFunc(word.FindAllString(name, -1), func(w string) bool {
		return !slices.Contains([]string{"test", "build", "compile", "compilation", "cargo"}, strings.ToLower(w)) && slices.Contains(in, w)
	})
}
