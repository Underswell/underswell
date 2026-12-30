package openimage

// LabelAsks says whether the agent asks the user something in the conversation that the image holds. The program
// writes it from the question that its turn has in hand, never from the conversation's text, and the images made
// of that one keep it. No label, or an empty one: not known.
const LabelAsks = "uw.open.asks"

// The two answers that are known.
const (
	AsksYes = "yes"
	AsksNo  = "no"
)

// AsksChange is the change of a commit that records the answer, "" for not known.
func AsksChange(asks string) string { return "LABEL " + LabelAsks + `="` + asks + `"` }
