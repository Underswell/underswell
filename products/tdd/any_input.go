package tdd

import (
	"errors"
	"fmt"
)

// Profiles are the language profiles of Products(), in its order.
func Profiles() []Profile {
	return []Profile{Java(), Rust(), CSharp(), Kotlin(), Python(), React(), Angular()}
}

// DecodeAnyInput reads the input of one TDD workflow, Go's or a profile's, by the rule the engine selects with
// (internal/product/select.go): exactly one decoder takes it. It returns the input and its workflow's key: tdd for Go,
// the language for a profile. A one-step input (expected files) is no TDD workflow's.
func DecodeAnyInput(raw []byte) (Input, string, error) {
	keys, ins, errs := []string{}, []Input{}, []error{}
	try := func(key string, decode func([]byte) (Input, error)) {
		in, err := decode(raw)
		if err != nil {
			errs = append(errs, languageError{key, fmt.Errorf("%s: %w", key, err)})
			return
		}
		keys, ins = append(keys, key), append(ins, in)
	}
	try("tdd", DecodeInput)
	for _, pr := range Profiles() {
		try(pr.Language, pr.Decode)
	}
	switch len(keys) {
	case 1:
		return ins[0], keys[0], nil
	case 0:
		return Input{}, "", fmt.Errorf("no TDD workflow takes the input: %w", errors.Join(ofLanguage(raw, errs)...))
	}
	return Input{}, "", fmt.Errorf("the TDD workflows %v all take the input", keys)
}
