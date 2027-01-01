package copilotrun

import (
	"bytes"
	"encoding/json"
	"strings"
)

// Why is a kind of error and what the person is told, in English and in Spanish.
type Why struct{ Kind, En, Es string }

func said(s string) string {
	if r := []rune(strings.TrimSpace(s)); len(r) > 300 {
		return string(r[:300])
	}
	return strings.TrimSpace(s)
}

var (
	whyToken = Why{"signin", "GitHub did not accept the token. In a terminal: underswell login copilot",
		"GitHub no acept\xc3\xb3 el token. En una terminal: underswell login copilot"}
	whyPermission = Why{"permission", "The token has no Copilot Requests permission. On GitHub, create a fine-grained token of your " +
		"personal account: tab Account, Add permissions, Copilot Requests. Then run: underswell login copilot",
		"El token no tiene el permiso Copilot Requests. En GitHub, cree un token fine-grained de su cuenta personal: " +
			"pesta\xc3\xb1a Account, Add permissions, Copilot Requests. Luego ejecute: underswell login copilot"}
	whyUnreached = Why{"cut", "Copilot could not reach GitHub", "Copilot no pudo conectar con GitHub"}
	whyFailed    = Why{"other", "Copilot ended with an error", "Copilot termin\xc3\xb3 con un error"}
	whyOpen      = Why{"other", "Copilot ended with a tool call that was never answered",
		"Copilot termin\xc3\xb3 con una llamada a una herramienta sin respuesta"}
	whyNoStart = Why{"untold", "Copilot did not say that it started: this turn does not count as good",
		"Copilot no dijo que hab\xc3\xada empezado: este turno no cuenta como bueno"}
	whyNoAnswer = Why{"untold", "Copilot gave no answer: this turn does not count as good",
		"Copilot no dio ninguna respuesta: este turno no cuenta como bueno"}
	whyUntold = Why{"untold", "Copilot did not say which model answered: this turn does not count as good",
		"Copilot no dijo qu\xc3\xa9 modelo respondi\xc3\xb3: este turno no cuenta como bueno"}
)

// errorWhy is the sentence of a session.error event, by its errorType and message.
func errorWhy(model, errorType, message string) Why {
	switch {
	case errorType == "quota" || errorType == "rate_limit" || errorType == "session_limits":
		return Why{"limit", "Your free or paid Copilot plan reached its limit. GitHub says: \"" + said(message) + "\"",
			"El plan gratis o de pago de Copilot lleg\xc3\xb3 a su l\xc3\xadmite. GitHub dice: \xc2\xab" + said(message) + "\xc2\xbb"}
	case strings.Contains(message, `Model "`+model+`" is not available.`):
		return Why{"model", "Copilot does not offer " + model + " on your plan. Choose Automatic, or a paid plan at GitHub.",
			"Copilot no ofrece " + model + " en su plan. Elija Autom\xc3\xa1tico, o un plan de pago en GitHub."}
	}
	return Why{"other", said(message), said(message)}
}

// StderrWhy is the kind of a run that ended before it had anything to say on its output.
func StderrWhy(stderr string) (Why, bool) {
	switch {
	case strings.Contains(stderr, "Failed to fetch PAT user login (401)"),
		strings.Contains(stderr, "No authentication information found"),
		strings.Contains(stderr, "uw: copilot is not signed in"):
		return whyToken, true
	case strings.Contains(stderr, "Authentication failed (Request ID"):
		return whyPermission, true
	case strings.Contains(stderr, "Failed to fetch PAT user login"), strings.Contains(stderr, "Failed to load models"):
		return whyUnreached, true
	}
	return Why{}, false
}

// Ended is why a run that no rule stopped did not end well.
func Ended(model, stderr string, kept []byte, sentence string) Why {
	if why, ok := StderrWhy(stderr); ok {
		return why
	}
	for _, line := range bytes.Split(kept, []byte("\n")) {
		var ev struct {
			Type string
			Data errorData
		}
		if json.Unmarshal(line, &ev) == nil && ev.Type == "session.error" {
			return errorWhy(strings.TrimPrefix(model, "copilot/"), ev.Data.Type, ev.Data.Message)
		}
	}
	for _, why := range []Why{whyNoStart, whyNoAnswer, whyUntold, whyOpen} {
		if sentence == why.En {
			return why
		}
	}
	return whyFailed
}
