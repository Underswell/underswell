package tdd

import (
	"errors"
	"fmt"
)

// quotedLanders are the one-step landers whose input a Planner quoted entry may be, beside Go's expected files, by the
// language of the workflow whose image runs the entry: Rust, then the other profiles'.
var quotedLanders = []struct {
	language string
	decode   func([]byte) (ExpectedFiles, error)
}{
	{"rust", func(raw []byte) (ExpectedFiles, error) {
		in, err := DecodeRustExpectedFiles(raw)
		return in.ExpectedFiles, err
	}},
	{"java", func(raw []byte) (ExpectedFiles, error) {
		in, err := DecodeJavaExpectedFiles(raw)
		return in.ExpectedFiles, err
	}},
	{"kotlin", func(raw []byte) (ExpectedFiles, error) {
		in, err := DecodeKotlinExpectedFiles(raw)
		return in.ExpectedFiles, err
	}},
	{"csharp", func(raw []byte) (ExpectedFiles, error) {
		in, err := DecodeCSharpExpectedFiles(raw)
		return in.ExpectedFiles, err
	}},
	{"python", func(raw []byte) (ExpectedFiles, error) {
		in, err := DecodePythonExpectedFiles(raw)
		return in.ExpectedFiles, err
	}},
	{"react", func(raw []byte) (ExpectedFiles, error) {
		in, err := DecodeReactExpectedFiles(raw)
		return in.ExpectedFiles, err
	}},
}

// DecodeQuotedInput reads the input of a Planner quoted entry: Go's expected files, or one lander's of quotedLanders,
// whichever exactly one decoder takes. It returns the expected files and the language of the workflow whose image runs
// the entry: "" for Go's one-step product, the lander's language otherwise.
func DecodeQuotedInput(raw []byte) (ExpectedFiles, string, error) {
	var files ExpectedFiles
	languages, errs := []string{}, []error{}
	take := func(language string, in ExpectedFiles, err error) {
		if err != nil {
			errs = append(errs, languageError{language, err})
			return
		}
		files, languages = in, append(languages, language)
	}
	goIn, goErr := DecodeExpectedFiles(raw)
	take("", goIn, goErr)
	for _, l := range quotedLanders {
		in, err := l.decode(raw)
		take(l.language, in, err)
	}
	switch len(languages) {
	case 1:
		return files, languages[0], nil
	case 0:
		return ExpectedFiles{}, "", fmt.Errorf("no quoted input takes it: %w", errors.Join(ofLanguage(raw, errs)...))
	}
	return ExpectedFiles{}, "", fmt.Errorf("the quoted inputs of the languages %q all take the input", languages)
}
