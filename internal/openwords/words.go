// Package talk holds the few words that an open project's turn says by itself, in the language of the person.
// The official build takes them from Bosun's own package, which is not in this repository.
package talk

import (
	"fmt"
	"strings"
)

// Lang is the language that the person is told in.
type Lang string

const (
	En Lang = "en"
	Es Lang = "es"
)

// LanguageOf is Spanish for words with a Spanish sign, or with more common Spanish words than English ones.
func LanguageOf(words string) Lang {
	lower := strings.ToLower(words)
	if strings.ContainsAny(lower, "\u00bf\u00a1\u00f1\u00e1\u00e9\u00ed\u00f3\u00fa") {
		return Es
	}
	score := 0
	for _, w := range strings.Fields(lower) {
		switch strings.Trim(w, ".,;:!?()\"'") {
		case "el", "la", "los", "las", "un", "una", "que", "de", "por", "para", "con", "haz", "agrega", "cambia", "quita", "del", "al":
			score++
		case "the", "an", "and", "to", "of", "with", "add", "change", "make", "remove", "fix", "my", "it", "is", "please", "for":
			score--
		}
	}
	if score > 0 {
		return Es
	}
	return En
}

// AnsweredBy names the models that answered a turn.
func AnsweredBy(l Lang, models []string) string {
	one, more, and := "Answered by %s", "Answered by %s", " and "
	if l == Es {
		one, more, and = "Respondi\u00f3 %s", "Respondieron %s", " y "
	}
	switch n := len(models); n {
	case 0:
		return ""
	case 1:
		return fmt.Sprintf(one, models[0])
	default:
		return fmt.Sprintf(more, strings.Join(models[:n-1], ", ")+and+models[n-1])
	}
}
