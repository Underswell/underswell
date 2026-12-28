package tdd

import "underswell/internal/product"

// Profile is a language profile of the TDD workflow: its language, also its model key; its approved observer
// command and pin version; its input decoder; its control patterns; its image.
type Profile struct {
	Language, Command string
	// DynamicCommand is the approved observer command of an attempt with prepared dependencies; empty runs Command.
	DynamicCommand string
	PinVersion     int
	Decode         func([]byte) (Input, error)
	Control        []string
	Image          string
	// Ecosystem is the toolchain ecosystem of a profile that names no image (angular: node); a profile with an Image takes its own.
	Ecosystem string
	// GradleCommand, GradleDecode and GradleControl are the approved observer command, the input decoder and the control
	// patterns of an attempt whose resolved build tool is gradle (ForBuildTool); an empty GradleCommand names no variant.
	GradleCommand string
	GradleDecode  func([]byte) (Input, error)
	GradleControl []string

	// Marker, when set, names further control files that depend on the files around them.
	Marker func(path string, has func(string) bool) string
}

// Workflow is the profile's TDD workflow tdd-<language>, keyed by its language, on its image, with no UW Vessel
// job. An unapproved command leaves the tool without an argv: product.Check refuses it. Every phase's one tool is
// the profile's observer command, with its pin, observation and brief. Its decoder reads the task input and gives
// each phase's write paths. Every phase judges the profile's control files (rule 8).
func (pr Profile) Workflow() product.Product {
	p := Workflow()
	p.Name, p.Key, p.ImageProfile, p.Remote, p.ToolTmp, p.Ecosystem = "tdd-"+pr.Language, pr.Language, pr.Image, nil, "", pr.Ecosystem // the installation's /tmp
	var argv []string
	for _, c := range product.Approved() {
		if c.Name == pr.Command {
			argv = c.Argv
		}
	}
	p.Tools = []product.Tool{{Name: pr.Command, Argv: argv, Timeout: Timeout, OutputCap: OutputCap, Kind: KindTestResult,
		Subject: SubjectTest, Result: ResultFor(argv, pr.PinVersion)}}
	p.Input = &product.TaskInput{Decode: func(raw []byte) error { _, err := pr.Decode(raw); return err }, Writes: writesFor(pr.Decode)}
	p.Pin, p.Observation, p.Brief = PinFor(pr.Command), ObserveFor(pr.Command), BriefFor(pr.Decode)
	p.SetGates = append(p.SetGates, controlGate(pr.Control, pr.Marker))
	for i := range p.Workflow {
		p.Workflow[i].Tools = []string{pr.Command}
		p.Workflow[i].SetGates = append(p.Workflow[i].SetGates, GateControlFiles)
	}
	if pr.DynamicCommand != "" {
		d := pr
		d.Command, d.DynamicCommand = pr.DynamicCommand, ""
		v := d.Workflow()
		p.Dynamic = &v
	}
	if pr.GradleCommand != "" {
		g := pr
		g.Command, g.Decode, g.Control, g.GradleCommand = pr.GradleCommand, pr.GradleDecode, pr.GradleControl, ""
		g.Marker = nil // the marker files are Maven's
		v := g.Workflow()
		v.Brief = gradleBriefFor(g.Decode)
		p.Gradle = &v
	}
	return p
}
