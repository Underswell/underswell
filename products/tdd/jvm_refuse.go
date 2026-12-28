package tdd

import (
	"slices"
	"strings"
	"unicode"
)

// jvmClean reports whether p, but for one final "/", is a clean relative path: no empty, "." or ".." component and no
// backslash, so that its module is the folder it names.
func jvmClean(p string) bool {
	if strings.ContainsRune(p, 92) {
		return false
	}
	for _, part := range strings.Split(strings.TrimSuffix(p, "/"), "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// jvmNamed reports whether p can name a test file: clean, no final "/", no ".git" component, which the observer's
// listing leaves out, and no control character or space but the ordinary one, which a test name refuses on its own.
func jvmNamed(p string) bool {
	return jvmClean(p) && !strings.HasSuffix(p, "/") && !slices.Contains(strings.Split(p, "/"), ".git") &&
		strings.IndexFunc(p, jvmBarred) < 0
}

// jvmBarred reports a control character or a space, but the ordinary one.
func jvmBarred(r rune) bool {
	return unicode.IsControl(r) || r != ' ' && unicode.IsSpace(r)
}

// jvmNote is the sentence a refusal adds for a test of a nested module folder or, for Kotlin, of a multiplatform set.
func jvmNote(p, root, language string) string {
	if module, ok := jvmSplit(p, root); ok && jvmNested(module) {
		return ": its module folder " + module + " lies under a test root"
	}
	if language != "kotlin" {
		return ""
	}
	for _, set := range []string{"src/commonTest/", "src/jvmTest/"} {
		if _, ok := jvmSplit(p, set); ok {
			return ": Kotlin multiplatform (src/commonTest, src/jvmTest) is not supported"
		}
	}
	return ""
}
