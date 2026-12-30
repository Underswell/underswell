package installcli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"time"

	"underswell/internal/wizard"
)

// wizardRequestLimit bounds one request to the wizard.
const wizardRequestLimit = 5 * time.Second

var errWizardAnswer = errors.New("the wizard's answer is not of the contract")

// wizardGet reads a path of the wizard: its status and, for 200, the JSON object.
func wizardGet(ctx context.Context, env Env, path string) (int, map[string]any, error) {
	ctx, cancel := context.WithTimeout(ctx, wizardRequestLimit)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+env.Images.consoleAddr()+path, nil)
	if err != nil {
		return 0, nil, err
	}
	res, err := (&http.Client{Transport: env.HTTP}).Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	var body map[string]any
	if res.StatusCode == http.StatusOK {
		err = json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&body)
	}
	return res.StatusCode, body, err
}

// wizardState reads GET /wizard/state: its five keys, and providers when the server says them, with values of the contract.
func wizardState(ctx context.Context, env Env) (map[string]any, error) {
	status, body, err := wizardGet(ctx, env, "/wizard/state")
	if err != nil {
		return nil, err
	}
	one := func(key string, values ...string) bool {
		v, ok := body[key].(string)
		return ok && slices.Contains(values, v)
	}
	refusal, present := body["refusal"]
	listed, said := body["providers"]
	keys := 5
	if said {
		keys = 6
	}
	if status != http.StatusOK || len(body) != keys || !present || said && !providerList(listed) || (refusal != nil && !one("refusal", wizard.Refusals...)) ||
		!one("mode", "wizard", "start", "running") || !one("account", "none", "exists") || !one("code", "valid", "expired", "none") ||
		!one("registration", "none", "pending", "refused", "registered") {
		return nil, errWizardAnswer
	}
	return body, nil
}

// wizardPending reads GET /wizard/registration: the pending request, or found false.
func wizardPending(ctx context.Context, env Env) (request wizard.Request, found bool, err error) {
	status, body, err := wizardGet(ctx, env, "/wizard/registration")
	switch {
	case err != nil:
		return request, false, err
	case status == http.StatusNoContent:
		return request, false, nil
	}
	id, a := body["id"].(string)
	name, b := body["name"].(string)
	folder, c := body["folder"].(string)
	if status != http.StatusOK || len(body) != 3 || !a || !b || !c || id == "" {
		return request, false, errWizardAnswer
	}
	request.ID, request.Name, request.Folder = id, name, folder
	return request, true, nil
}

// providerList says whether v is a list of distinct providers of the closed set.
func providerList(v any) bool {
	list, ok := v.([]any)
	if !ok {
		return false
	}
	seen := map[string]bool{}
	for _, e := range list {
		name, ok := e.(string)
		if !ok || seen[name] || !slices.Contains(wizard.Providers, name) {
			return false
		}
		seen[name] = true
	}
	return true
}
