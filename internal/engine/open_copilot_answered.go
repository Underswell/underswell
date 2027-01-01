package engine

import (
	"context"
	"encoding/json"
	"strings"

	talk "underswell/internal/openwords"
)

// sayWhoAnswered tells the person, at the end of a Copilot turn that no rule stopped, who answered; a stopped turn
// has no last line, so it names the model as the program's messages did.
func (o OpenAgent) sayWhoAnswered(ctx, after context.Context, a *attempt) {
	v := a.verdict
	if o.Live == nil || a.runtime().Name() != "copilot" || v.Violation != nil {
		return
	}
	if v.Result != nil {
		var u struct{ Answered []string }
		if json.Unmarshal(v.Result.Usage, &u) == nil && len(u.Answered) > 0 {
			o.Live(true, talk.AnsweredBy(o.Lang, u.Answered))
		}
		return
	}
	if ctx.Err() == nil && !a.timedOut {
		return
	}
	res, _ := o.Engine.docker(after, "logs", IdentityName(a.id))
	chosen := ""
	for _, line := range strings.Split(res.Stdout, "\n") {
		var ev struct {
			Type string
			Data struct{ Model string }
		}
		if json.Unmarshal([]byte(line), &ev) == nil && ev.Type == "assistant.message" && ev.Data.Model != "" {
			chosen = ev.Data.Model
		}
	}
	if chosen != "" {
		said := "Stopped. Chosen: " + chosen + ". Credits not known."
		if o.Lang == talk.Es {
			said = "Detenido. Eligi\u00f3: " + chosen + ". Cr\u00e9ditos no conocidos."
		}
		o.Live(true, said)
	}
}
