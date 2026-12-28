package tdd

import (
	"fmt"
	"strings"
	"time"

	"underswell/internal/product"
)

// The times of the open workflow: the agent builds and tests real projects, and the judge runs all their tests.
const (
	openAgentTimeout  = 60 * time.Minute
	openJudgeTimeout  = 90 * time.Minute
	openVerifyTimeout = 100 * time.Minute
)

// OpenWorkflow is tdd-open: the TDD workflow's three phases in the project's own image.
func OpenWorkflow() product.Product {
	p := Workflow()
	p.Name, p.Open, p.Ecosystem, p.StartStep, p.ToolTmp, p.Remote = "tdd-open", true, "", nil, "", nil
	p.RunTimeout, p.VerifyTimeout = openAgentTimeout, openVerifyTimeout
	p.Input, p.Pin, p.Observation = openTaskInput(), PinFor(openObserverName), observeFor(openObserverName, openForms)
	p.Brief = &product.Brief{Kind: KindPhaseInput, Subject: SubjectPhaseInput, Encode: encodeOpenBrief, Prompt: preambleFrom(DecodeOpenInput, openPreamble)}
	p.SetGates = setGatesOf(openPhaseGates(), openForms)
	p.Tools = []product.Tool{{Name: openObserverName, Argv: []string{openJudge}, Timeout: openJudgeTimeout, OutputCap: OutputCap,
		Kind: KindTestResult, Subject: SubjectTest, Result: observeOpen, EnvFor: openEnv}}
	openKinds(p.Kinds)
	for i := range p.Workflow {
		p.Workflow[i].Tools = []string{openObserverName}
	}
	return p
}

func openPreamble(phase Phase, _ string, in Input) string {
	file := in.TestPaths[0]
	task := map[Phase]string{
		Analyst: "Write the plain test that a person would write for this, in " + file + ", with the name of the test " + in.RequiredTest + ". " +
			"It may use names that do not exist yet; a test that does not compile for that reason is right. No reflection, no test that starts a compiler. " +
			"Change no other file that is already there, and do not make the change itself.",
		Developer: "Make the change so that the test " + in.RequiredTest + " passes and nothing that passed before fails. Do not change " + file + ".",
		Refactorer: "The test " + in.RequiredTest + " passes. Simplify what this change added, if anything is worth it, and keep every test as it is. " +
			"Do not change " + file + ". If nothing is worth changing, commit nothing.",
	}[phase]
	return strings.Join([]string{
		fmt.Sprintf("Underswell, open mode, phase %s. The project is at /project, with its own tools and services; you can run its commands there.", phase),
		"What the project needs to run is written in /uw/project.json.",
		task,
		"Delete the output files that your own commands made. Your work is recorded only by the commit tool. The task follows.",
	}, "\n")
}
