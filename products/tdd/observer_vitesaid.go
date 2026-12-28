package tdd

import (
	"slices"
	"strings"
)

// viteSaidHeading starts the one error of a failed Vite build, on its standard error.
const viteSaidHeading = "error during build:"

// viteNoEntry reports whether said, the standard error of a Vite build, holds one error and it is exactly Vite's own
// "the entry module index.html of the run folder cannot be resolved": the form of Vite 5, 6 and 7 (Rollup) or of
// Vite 8 (Rolldown), with stack frames of the installed modules only. Measured on 5.4, 6.4, 7.3 and 8.4.
func viteNoEntry(said string) bool {
	nl, q := string(rune(10)), string(rune(34))
	_, after, found := strings.Cut(said, viteSaidHeading+nl)
	if !found || strings.Count(said, viteSaidHeading) != 1 {
		return false
	}
	lines := strings.Split(strings.TrimRight(after, nl), nl)
	head, indent := []string{"Could not resolve entry module " + q + "index.html" + q + "."}, "    "
	rolldown := strings.HasPrefix(lines[0], "  ")
	if rolldown {
		head = []string{"  Build failed with 1 error:", "  ", "  [UNRESOLVED_ENTRY] Cannot resolve entry module index.html.", "  "}
		indent = "      "
	}
	if len(lines) <= len(head) || !slices.Equal(lines[:len(head)], head) {
		return false
	}
	frames := slices.Clone(lines[len(head):])
	if rolldown {
		n := len(frames) - 2 // the error's own fields, which Node prints after its last frame
		if n < 1 || frames[n] != "    errors: [Getter/Setter]" || frames[n+1] != "  }" {
			return false
		}
		last, opened := strings.CutSuffix(frames[n-1], " {")
		if !opened {
			return false
		}
		frames = append(frames[:n-1], last)
	}
	return !slices.ContainsFunc(frames, func(line string) bool { return !viteFrame(line, indent) })
}

// viteFrame reports whether line is a stack frame in the installed modules, or in Node's Promise.all.
func viteFrame(line, indent string) bool {
	rest, ok := strings.CutPrefix(line, indent+"at ")
	rest = strings.TrimPrefix(rest, "async ")
	if strings.HasPrefix(rest, "Promise.all (index ") {
		return ok && strings.HasSuffix(rest, ")")
	}
	if _, where, called := strings.Cut(rest, " ("); called {
		if rest, called = strings.CutSuffix(where, ")"); !called {
			return false
		}
	}
	return ok && strings.HasPrefix(rest, "file:///node_modules/") && !strings.ContainsAny(rest, " ()")
}
