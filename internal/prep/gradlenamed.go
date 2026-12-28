package prep

import (
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
)

var (
	dquote, apostrophe = string(rune(34)), string(rune(39))
	// The two kinds of quoted literal on one line, each matched on its own.
	literals = []*regexp.Regexp{regexp.MustCompile(dquote + "[^" + dquote + nl + "]*" + dquote),
		regexp.MustCompile(apostrophe + "[^" + apostrophe + nl + "]*" + apostrophe)}
	// rootPrefix is the one leading variable or slash a literal path may start with.
	rootPrefix  = regexp.MustCompile("^([$][{][^}]*[}]/|[$][A-Za-z0-9_]+/|/)")
	scriptKinds = []string{".gradle", ".kts", ".kt", ".groovy", ".java"}
	dataKinds   = []string{".properties", ".txt", ".md", ".json", ".toml", ".yml", ".yaml", ".xml"}
	dataNames   = []string{".version", "VERSION", "version"}
	// secretWords in a folder or a file name keep a file from the two rules that add data files; - and _ are not told apart.
	secretWords = []string{"secret", "credential", "password", "keystore", "accesstoken", "signingkey", "apikey"}
)

// GradleScript says whether the input p of a Gradle preparation is a script whose literals may name a file.
func GradleScript(p string) bool { return slices.Contains(scriptKinds, path.Ext(p)) }

// GradleNamed gives, sorted, the data files of paths that a quoted literal of a script names, from the root or from the
// script's folder. Only listed text kinds, so no source file; nothing withheld; no code is run. A named file is only a
// candidate: one that git tracks and the exclusions let pass. The text is matched, not read as code, so a literal in a
// comment names a file too (recorded limit).
func GradleNamed(scripts map[string][]byte, paths []string) []string {
	ok := map[string]bool{}
	for _, p := range paths {
		ok[p] = (slices.Contains(dataKinds, path.Ext(p)) || slices.Contains(dataNames, path.Base(p))) && !withheld(p)
	}
	found := map[string]bool{}
	for script, text := range scripts {
		for _, re := range literals {
			for _, l := range re.FindAllString(string(text), -1) {
				s := rootPrefix.ReplaceAllString(l[1:len(l)-1], "")
				for _, dir := range []string{".", path.Dir(script)} {
					if c := path.Join(dir, s); ok[c] {
						found[c] = true
					}
				}
			}
		}
	}
	return slices.Sorted(maps.Keys(found))
}

// withheld says that no data file rule takes p: it lies in a source or CI folder, or a folder or its name may hold a
// secret. Every element of the path is matched without regard to case.
func withheld(p string) bool {
	parts := strings.Split(strings.ToLower(p), "/")
	plain := strings.NewReplacer("-", "", "_", "")
	for i, s := range parts {
		if i < len(parts)-1 && (s == "src" || s == ".git" || s == ".github") {
			return true
		}
		w := plain.Replace(s)
		if s == "local.properties" || slices.ContainsFunc(secretWords, func(x string) bool { return strings.Contains(w, x) }) {
			return true
		}
	}
	return false
}
