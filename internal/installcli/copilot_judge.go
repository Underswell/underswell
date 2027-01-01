package installcli

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"underswell/internal/copilotrun"
	"underswell/internal/streamwatch"
)

const (
	copilotModel = "copilot/auto"
	copilotWord  = "Answer with the single word: ready."
)

// copilotJudge says who answered, or why the question did not end well. Only a whole good stream of a
// container that ended with 0 is an answer.
func copilotJudge(res Result) (string, *copilotrun.Why, error) {
	if why, ok := copilotrun.StderrWhy(res.Stderr); ok {
		return "", &why, nil
	}
	v, err := copilotrun.LoginWatch(strings.NewReader(res.Stdout), copilotModel, func(streamwatch.Violation) {})
	switch {
	case err != nil:
		return "", nil, err
	case v.Violation != nil:
		return "", nil, errors.New("the question was refused (" + v.Violation.Reason + "): " + v.Violation.Detail)
	case v.Result != nil && v.Result.IsError:
		why := copilotrun.Ended(copilotModel, res.Stderr, []byte(res.Stdout), v.Result.Subtype)
		return "", &why, nil
	case v.Result != nil && res.Exit == 0:
		var u struct{ Answered []string }
		if err := json.Unmarshal(v.Result.Usage, &u); err != nil {
			return "", nil, err
		}
		return strings.Join(u.Answered, ", "), nil, nil
	case strings.Contains(res.Stdout, `"session.error"`):
		why := copilotrun.Ended(copilotModel, res.Stderr, []byte(res.Stdout), "")
		return "", &why, nil
	}
	return "", nil, fmt.Errorf("the question got no answer (exit %d): %s", res.Exit, lastLine(res.Stderr))
}
