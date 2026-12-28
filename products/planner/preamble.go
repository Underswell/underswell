package planner

import (
	"fmt"
	"strings"

	"underswell/internal/product"
)

// Brief is the Planner's brief: a Prompt only, so it records no entry. The engine puts its text before
// the task's instruction: the plan's files, the base commit, and that the work is recorded only when the
// agent calls the commit tool on top of that commit. And that a file at the base commit needs no _base
// copy unless a quoted entry replaces text in it.
func Brief() *product.Brief {
	return &product.Brief{Prompt: prompt}
}

// prompt builds the Planner preamble from the brief's facts: the base commit and the task's input.
func prompt(f product.BriefFacts) (string, error) {
	if f.Input == nil {
		return "", fmt.Errorf("the Planner preamble: the task has no input")
	}
	in, err := DecodeInput(f.Input)
	if err != nil {
		return "", err
	}
	text := Preamble(f.BaseCommit, in)
	if len(text) > MaxPreambleBytes {
		return "", fmt.Errorf("the Planner preamble has %d bytes, over %d", len(text), MaxPreambleBytes)
	}
	return text, nil
}

// Preamble is the Planner's text for a task with input in, starting from the commit base.
func Preamble(base string, in Input) string {
	dir := "plans/" + in.Plan + "/"
	return strings.Join([]string{
		"Underswell Planner. This task writes the plan " + proseValue(in.Plan) + " for the design note whose path is the note path of the example below. Write only files under " + proseValue(dir) + ": its plan.json and the files of its entries.",
		"You work with file tools only (list_dir, read_file, write_file, replace_text, commit) and cannot run commands or tests.",
		PlanSchema(base, in),
		InputSchema(),
		TestNames(),
		PlanRules(),
		"A file at the base commit needs no copy under _base/: write its base as \"derived\" (the server takes its digest). Copy a file only for a quoted entry that replaces text in it.",
		"Your work is recorded only by the commit tool, on top of the base commit " + proseValue(base) + ". Do not end your turn before you have called commit.",
		"The task follows.",
	}, string(rune(10)))
}
