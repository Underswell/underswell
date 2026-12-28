package prep

import "strings"

// goUnescape undoes the case encoding of the module cache: an upper case letter is an exclamation mark and its lower case.
func goUnescape(s string) (string, bool) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '!' {
			b.WriteByte(s[i])
			continue
		}
		if i+1 >= len(s) || s[i+1] < 'a' || s[i+1] > 'z' {
			return "", false
		}
		b.WriteByte(s[i+1] - 'a' + 'A')
		i++
	}
	return b.String(), true
}
