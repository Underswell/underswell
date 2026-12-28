package planner

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"underswell/internal/plan"
	"underswell/internal/product"
	"underswell/products/tdd"
)

// openKey is the workflow of an open entry's input.
const openKey = "open"

// OpenProduct is the Planner of a server with an open project (cut 2): the same product with another text, and gates
// that also take an open entry. A server without an open project keeps Product.
func OpenProduct() product.Product {
	p := Product()
	p.Brief = &product.Brief{Prompt: openPrompt}
	p.Gates = []product.Gate{{Name: GatePlanCheck, Kind: KindPlanFiles, Judge: openPlanCheck}}
	p.SetGates = []product.SetGate{PlanBaseGate(true)}
	return p
}

func openPlanCheck(ev product.Evidence) product.Judgment {
	p, err := decodePlanFiles(ev.Payload)
	if err != nil {
		return product.Judgment{Reason: err.Error()}
	}
	files := map[string][]byte{}
	for name, text := range p.Files {
		files[name] = []byte(text)
	}
	refusals := CheckFilesAt(files, "", nil, true)
	return product.Judgment{Passed: len(refusals) == 0, Reason: strings.Join(refusals, "; ")}
}

// closedEntries refuses, in the plans that are new in the task, an input that is not of the open form.
func closedEntries(files map[string][]byte, tree map[string]string) []string {
	var refusals []string
	for _, name := range slices.Sorted(maps.Keys(files)) {
		parts := strings.Split(name, "/")
		if len(parts) != 4 || parts[0] != "plans" || path.Base(name) != "input.json" || tree["plans/"+parts[1]+"/plan.json"] != "" {
			continue
		}
		if !tdd.IsOpenInput(files[name]) {
			refusals = append(refusals, name+`: this project is open: every entry is open-tdd with {"version":1,"language":"open","required_test":"path/of/test::name"}`)
		}
	}
	return refusals
}

func openPrompt(f product.BriefFacts) (string, error) {
	if f.Input == nil {
		return "", fmt.Errorf("the Planner preamble: the task has no input")
	}
	in, err := DecodeInput(f.Input)
	if err != nil {
		return "", err
	}
	text := openPreamble(f.BaseCommit, in)
	if len(text) > MaxPreambleBytes {
		return "", fmt.Errorf("the Planner preamble has %d bytes, over %d", len(text), MaxPreambleBytes)
	}
	return text, nil
}

func openPreamble(base string, in Input) string {
	dir := "plans/" + in.Plan + "/"
	example := fmt.Sprintf(`{"version":1,"note":%s,"note_sha256":%s,"base":%s,"entries":[{"label":"E1","kind":"open-tdd","waits_for":"","bases":{"test/total_test.py":"derived"},"edits":[]}]}`,
		jsonText(in.Note), jsonText(in.NoteSHA256), jsonText(base))
	return strings.Join([]string{
		"Underswell Planner, open mode. This task writes the plan " + proseValue(in.Plan) + " for the design note whose path is the note path of the example below. Write only files under " + proseValue(dir) + ": its plan.json and the files of its entries.",
		"You work with file tools only (list_dir, read_file, write_file, replace_text, commit) and cannot run commands or tests.",
		"The project may be of any language and build system. Read the repository and find how its own tests are written and run. Do not ask the user for a command: the project is already prepared to run its tests.",
		"plan.json is one JSON object with exactly the keys version, note, note_sha256, base and entries. Copy version, note, note_sha256 and base from the example: you cannot compute them. Each entry has exactly the keys label, kind, waits_for, bases and edits.",
		"Write 1 to " + strconv.Itoa(plan.MaxEntries) + " small entries, in the order in which they are made. label is unique and matches [A-Za-z0-9-]{1,32}; kind is 'open-tdd'; waits_for is '' for the first entry and the label of the entry before it for every other; edits is [].",
		"bases has one key for each file that the entry changes, as far as known, and at least the test's file, which may exist or not, each with the value 'derived'. A path is relative, without . or .. or .git parts and without *.",
		"Each entry has, in " + proseValue(dir) + ", <label>/fence.txt and <label>/input.json, and no other file.",
		"Example plan.json, one line: " + example,
		`input.json is {"version":1,"language":"open","required_test":"path/of/test::name"} with exactly these three keys: the test file, then the name of one new test in it, in the form that the project's own runner takes to run that test alone and writes in its report.`,
		`Example input.json: {"version":1,"language":"open","required_test":"test/total_test.py::test_total_adds"}`,
		"fence.txt says the task of the entry: 1 to " + strconv.Itoa(plan.MaxFenceBytes) + " bytes of printable ASCII, tabs and line feeds. Ask for the plain test that a person would write for this.",
		"The files of the project get no word of Underswell, of this plan or of its entries: fence.txt asks for names and comments that the project itself would have.",
		"Your work is recorded only by the commit tool, on top of the base commit " + proseValue(base) + ". Do not end your turn before you have called commit.",
		"The task follows.",
	}, "\n")
}
