package tdd

import (
	"strings"

	"underswell/internal/product"
)

// The reasons of a task whose build was not checked.
const (
	uncheckedPage    = "the build was not checked and the project had the page "
	uncheckedTouched = "the build was not checked, and the task adds, removes or changes "
)

// reactExpectedFilesGate is the React lander's expected-files gate. An unchecked build lands only when the start tree
// holds no page of the project, for every kind of task, and the task touches no file the build reads.
func reactExpectedFilesGate() product.SetGate {
	gate := ExpectedFilesGate()
	judge := gate.Judge
	gate.Judge = func(f product.SetFacts) product.Judgment {
		j := judge(f)
		if !j.Passed {
			return j
		}
		var p Payload
		rec, noResult := product.One(f.Phase.Records, KindTestResult, SubjectTest)
		if noResult == nil {
			p, noResult = Decode(rec.Payload)
		}
		if noResult == nil && len(p.Unchecked) == 0 {
			return j
		}
		given, m, err := reactManifests(f.Phase.Records)
		if err != nil {
			return product.Judgment{Reason: "settled set: " + err.Error()}
		}
		reason := ""
		if page := startPage(m[0].Entries); page != "" {
			reason = uncheckedPage + page
		} else if touched := buildFilesTouched(m, given); len(touched) != 0 {
			reason = uncheckedTouched + strings.Join(touched, ", ")
		}
		switch {
		case reason == "":
			return j
		case noResult != nil:
			return product.Judgment{Reason: "settled set: " + noResult.Error()}
		}
		return product.Judgment{Reason: reason}
	}
	return gate
}

// reactManifests reads the start and final manifests of every kind of task: a dependency change is briefed given false
// and ExpectedFilesGate reads none for it.
func reactManifests(recs []product.Record) (given bool, m [2]ProtectedTests, err error) {
	b, _, err := expectedSet(recs)
	for i, s := range []string{SubjectStartManifest, SubjectManifest} {
		var rec product.Record
		if err == nil {
			rec, err = product.One(recs, KindProtectedTests, s)
		}
		if err == nil {
			m[i], err = DecodeManifest(rec.Payload)
		}
	}
	return b.Given, m, err
}
