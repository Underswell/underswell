package api

import "underswell/internal/storage"

// verification is how a settled run's verdict was reached (console v2 S1d), derived on read from what the view
// holds, never from the reason's text:
//
//	rerun-matched a second observer run completed and agreed rerun-differed a second observer run
//	completed and did not agree one-run-rebuild a rebuild in which no model ran, judged on its recorded
//	result pending no verdict yet: the verifier is judging it unknown anything else: no verdict will come,
//	or none of the above shows
func verification(v RunView) string {
	j := v.Judgment
	switch {
	case j == nil && v.Verifying():
		return "pending"
	case j == nil:
		return "unknown"
	case j.Agree != nil && *j.Agree:
		return "rerun-matched"
	case j.Agree != nil:
		return "rerun-differed"
	case v.Model == storage.RebuildModel && j.Outcome != "error":
		return "one-run-rebuild"
	}
	return "unknown"
}
