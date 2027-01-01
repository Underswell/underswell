package engine

// turnJudge is a runtime whose setup is judged for the model that the turn asked for.
type turnJudge interface {
	SetupOfTurn(model string, stderr func() string) *SetupRecord
}

func setupOf(rt Runtime, model string, stderr func() string) *SetupRecord {
	if t, ok := rt.(turnJudge); ok {
		return t.SetupOfTurn(model, stderr)
	}
	return rt.Setup(stderr)
}
