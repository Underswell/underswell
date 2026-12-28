package planner

import (
	"errors"
	"fmt"
	"regexp"

	"underswell/internal/plan"
	"underswell/internal/product"
	"underswell/internal/writepaths"
)

// MaxAttempts is the attempts of one entry: the second only after an infrastructure error.
const MaxAttempts = 2

// The modes of a Planner task: ModePlan writes the plan only, and ModePlanAndRun also hands the
// landed plan to the sequencer.
const (
	ModePlan       = "plan"
	ModePlanAndRun = "plan_and_run"
)

// Input is the Planner task's input: the accepted note and its digest, the plan's id (the task
// writes plans/<plan>/ only), the mode and the plan's budget.
type Input struct {
	Version     int    "json:\"version\""
	Note        string "json:\"note\""
	NoteSHA256  string "json:\"note_sha256\""
	Plan        string "json:\"plan\""
	Mode        string "json:\"mode\""
	MaxEntries  int    "json:\"max_entries\""
	MaxAttempts int    "json:\"max_attempts\""
}

var (
	inputNoteForm   = regexp.MustCompile(`^docs/design-notes/[^/]+\.md$`)
	inputDigestForm = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	inputPlanForm   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
)

// DecodeInput reads the Planner's input strictly. (checked) PLPb: DecodeInput refuses a missing or unknown mode.
// (checked)
func DecodeInput(raw []byte) (Input, error) {
	var in Input
	if err := plan.DecodeStrict(raw, &in); err != nil {
		return Input{}, err
	}
	var problems []error
	if in.Version != 1 {
		problems = append(problems, fmt.Errorf("version %d is not 1", in.Version))
	}
	if !inputNoteForm.MatchString(in.Note) || writepaths.Check([]string{in.Note}) != nil {
		problems = append(problems, fmt.Errorf("invalid note %q", in.Note))
	}
	if !inputDigestForm.MatchString(in.NoteSHA256) {
		problems = append(problems, fmt.Errorf("invalid note_sha256 %q", in.NoteSHA256))
	}
	if !inputPlanForm.MatchString(in.Plan) {
		problems = append(problems, fmt.Errorf("invalid plan %q", in.Plan))
	}
	if in.Mode != ModePlan && in.Mode != ModePlanAndRun {
		problems = append(problems, fmt.Errorf("invalid mode %q", in.Mode))
	}
	if in.MaxEntries < 1 || in.MaxEntries > plan.MaxEntries {
		problems = append(problems, fmt.Errorf("max_entries %d is outside 1 to %d", in.MaxEntries, plan.MaxEntries))
	}
	if in.MaxAttempts < 1 || in.MaxAttempts > MaxAttempts {
		problems = append(problems, fmt.Errorf("max_attempts %d is outside 1 to %d", in.MaxAttempts, MaxAttempts))
	}
	if err := errors.Join(problems...); err != nil {
		return Input{}, err
	}
	return in, nil
}

// TaskInput registers Input as the Planner's required task input. PLPe: TaskInput's PlanOf names the plan of a
// plan_and_run task only. (checked)
func TaskInput() *product.TaskInput {
	return &product.TaskInput{
		Decode: func(raw []byte) error { _, err := DecodeInput(raw); return err },
		Writes: inputWrites,
		PlanOf: func(raw []byte) (string, bool) {
			input, err := DecodeInput(raw)
			if err != nil || input.Mode != ModePlanAndRun {
				return "", false
			}
			return input.Plan, true
		},
	}
}

// inputWrites is each step's write paths (task P2b).
func inputWrites(raw []byte, step int) ([]string, error) {
	in, err := DecodeInput(raw)
	if err != nil {
		return nil, err
	}
	if step != 0 {
		return nil, fmt.Errorf("invalid Planner step %d; want 0", step)
	}
	return []string{"plans/" + in.Plan + "/"}, nil
}
