package tdd

import (
	"encoding/json"
	"slices"
)

// languageError is one decoder's refusal of an input, under its key: tdd or "" for Go, else the language. Its text is
// the refusal's own.
type languageError struct {
	key string
	error
}

func (e languageError) Unwrap() error { return e.error }

// languageNames holds the value of each key that encoding/json reads as the field language, in any case; "" for a
// value that is no string.
type languageNames []string

func (n *languageNames) UnmarshalJSON(raw []byte) error {
	var name string
	if json.Unmarshal(raw, &name) != nil {
		name = ""
	}
	*n = append(*n, name)
	return nil
}

// namedLanguage is the language raw names, its key matched as the decoders match it (a struct field): "" when raw is
// not one JSON object, has no such key, or its keys do not all hold the same string.
func namedLanguage(raw []byte) string {
	var in struct {
		Language languageNames
	}
	if json.Unmarshal(raw, &in) != nil || len(in.Language) == 0 {
		return ""
	}
	for _, name := range in.Language {
		if name != in.Language[0] {
			return ""
		}
	}
	return in.Language[0]
}

// ofLanguage keeps, of the refusals of an input no decoder takes, only the one of the language the input names. It
// keeps them all when the input names none or one that none of errs belongs to. It decides nothing about the input.
func ofLanguage(raw []byte, errs []error) []error {
	named := namedLanguage(raw)
	if named == "" {
		return errs
	}
	own := slices.IndexFunc(errs, func(err error) bool {
		e, ok := err.(languageError)
		if !ok {
			return false
		}
		if e.key == "" || e.key == "tdd" {
			return named == "go"
		}
		return e.key == named
	})
	if own < 0 {
		return errs
	}
	return errs[own : own+1]
}
