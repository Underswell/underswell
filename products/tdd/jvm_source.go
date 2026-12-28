package tdd

import (
	"errors"
	"strings"
)

// A reader of the little of a Java or Kotlin source that says which top-level classes it declares: its package line and
// the name after class, interface, object (Kotlin), enum or record (Java) outside every brace.

// jvmDeclared are the full names of the top-level classes src declares; a source it cannot read declares none.
func jvmDeclared(src string, kotlin bool) ([]string, error) {
	t, err := jvmTokens(src, kotlin)
	if err != nil {
		return nil, err
	}
	words := map[string]bool{"class": true, "interface": true, "enum": !kotlin, "record": !kotlin, "object": kotlin}
	var pkg string
	var names []string
	depth := 0
	for i := 0; i < len(t) && depth >= 0; i++ {
		switch {
		case t[i] == "{":
			depth++
		case t[i] == "}":
			depth--
		case depth != 0:
		case t[i] == "package":
			if pkg != "" || len(names) != 0 {
				return nil, errors.New("a second or late package line")
			}
			for {
				part, ok := jvmName(t, i+1)
				if !ok {
					return nil, errors.New("a package line without a name")
				}
				pkg, i = pkg+part+".", i+1
				if i+1 >= len(t) || t[i+1] != "." {
					break
				}
				i++
			}
		case words[t[i]] && (i == 0 || t[i-1] != "." && t[i-1] != ":"):
			if name, ok := jvmName(t, i+1); ok {
				names = append(names, pkg+name)
			}
		}
	}
	if depth != 0 {
		return nil, errors.New("braces that do not match")
	}
	return names, nil
}

// jvmName is the identifier that the token at i is, if it is one; a quoted one loses its mark.
func jvmName(t []string, i int) (string, bool) {
	if i >= len(t) {
		return "", false
	}
	if name, ok := strings.CutPrefix(t[i], string(rune(96))); ok {
		return name, true
	}
	return t[i], jvmStarts([]rune(t[i])[0], false)
}
