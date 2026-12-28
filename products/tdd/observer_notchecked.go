package tdd

import (
	"encoding/json"
	"strings"
)

// A check that the observer could not make is said in the run's record, in words (a library has no Vite
// application, so its build checked nothing).

// NoViteBuild is the record of a run whose build step had no application to build.
const NoViteBuild = "build: this project has no Vite application build: the build was not checked"

// The record is an event of its own, with no package, so it is no failed package and no file name.
const uncheckedAction = "unchecked"

type uncheckedEvent struct{ Action, Unchecked string }

// uncheckedEmit writes the event of each check not run and gives the other files.
func uncheckedEmit(encoder *json.Encoder, files []VitestFile) []VitestFile {
	var rest []VitestFile
	for _, f := range files {
		if f.Unchecked == "" {
			rest = append(rest, f)
			continue
		}
		_ = encoder.Encode(uncheckedEvent{Action: uncheckedAction, Unchecked: f.Unchecked})
	}
	return rest
}

// uncheckedIn reads from a run's event stream the checks that were not run.
func uncheckedIn(stream []byte) []string {
	for _, line := range strings.Split(string(stream), string(rune(10))) {
		var ev uncheckedEvent
		if json.Unmarshal([]byte(line), &ev) == nil && ev.Action == uncheckedAction && ev.Unchecked == NoViteBuild {
			return []string{NoViteBuild}
		}
	}
	return nil
}
