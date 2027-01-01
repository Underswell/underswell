package engine

import "underswell/internal/opencoderun"

func ocEnv() []string               { return opencoderun.TurnEnv() }
func ocCheckEnv(env []string) error { return opencoderun.CheckTurnEnv(env) }
func ocScript(model string, open bool) (string, error) {
	return opencoderun.TurnScript(model, open)
}

func ocJudge(model string, open bool, stderr string) *SetupRecord {
	payload, problem := opencoderun.CheckTurnSetup(stderr, model, open)
	return &SetupRecord{Kind: KindMCPConfig, Subject: SubjectOpenCodeSetup, Payload: payload, Problem: problem}
}
