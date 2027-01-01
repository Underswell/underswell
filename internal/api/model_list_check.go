package api

import (
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"underswell/internal/models"
)

// A nickname is 1 to 40 visible characters, with no control or direction mark.
func validNickname(s string) bool {
	return utf8.RuneCountInString(s) <= 40 && strings.TrimSpace(s) != "" &&
		strings.IndexFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) < 0
}

type proveRequest struct{ ID, Runtime, Name, Effort, Nickname, Trains string }

// check refuses what the store or the turn would refuse later, after the turn was paid. The nickname may be left
// out only for a name that has its row already.
func (q *proveRequest) check(listed bool) error {
	if q.Trains == "" {
		q.Trains = "unknown"
	}
	switch {
	case !uuid.MatchString(q.ID):
		return errors.New("the id of a proof is a UUID in small letters")
	case !slices.Contains([]string{"yes", "no", "unknown"}, q.Trains):
		return errors.New("trains is yes, no or unknown")
	case !validNickname(q.Nickname) && (q.Nickname != "" || !listed):
		return errors.New("a nickname is 1 to 40 visible characters")
	}
	if err := models.ValidateName(q.Runtime, q.Name); err != nil {
		return err
	}
	return models.ValidateEntry(models.Entry{Runtime: q.Runtime, Product: "proof", Role: "proof", Model: q.Name, Effort: q.Effort})
}
