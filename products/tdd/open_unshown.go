package tdd

import (
	"fmt"

	"underswell/internal/openresult"
)

// unshown is what a person can act on, added to the refusal where the judge kept what the whole suite shows.
func unshown(o openresult.Result) string {
	if o.Whole == nil {
		return ""
	}
	return fmt.Sprintf("\nIn the run of the project's command for one test, the report has no case of the asked name. The whole suite passed with %d cases. Create the task again with the name as the project's runner writes it.", o.Whole.Cases)
}
