package planner

// openRules and quotedRules describe each key of tdd.Input and of a quoted input (a single quote stands for a double quote in the final text, so no rule holds an apostrophe).
var openRules = map[string]string{
	"version":        "is 1",
	"required_test":  "is the one test that the entry makes pass, named as the test names line below says",
	"baseline_tests": "is always present: the other tests that must stay green, sorted, without repeats, [] if none",
	"test_paths":     "lists the new test files the entry creates (absent at the base commit and not written by an earlier entry), sorted, without repeats, not empty",
	"implementation": "lists the other files the entry changes, sorted, without repeats, not empty, none of them in 'test_paths'",
	"language":       "may be left out for Go (or written go), else it is the language of the project: @LANGUAGES@",
}

var quotedRules = map[string]string{
	"version":        "is 1",
	"expected_files": "has one key for each key of 'bases' of the entry, each with the value '*after:<that path>', which the server replaces by the digest of the after file (you cannot compute digests); a path with a space, a double quote, a backslash, a * or a character outside visible ASCII cannot carry the placeholder, so choose a path that can carry it",
	"language":       "must be left out for Go, else it is the language of the project: @LANGUAGES@",
}
