package prep

// tailLines is how many of a failed recipe's last output lines its diagnostic quotes when no tool's form gives lines.
const tailLines = 8

// PrepareDiagnostics are the diagnostics of a preparation that failed with err and outcome o: Diagnose's, quoting
// the recipe's last output lines (uw-prep redacted them) when the recipe failed, and named no-space when that output
// says the device was full; then, for pip, one note per requirement with no wheel for python; then the denied hosts
// (item 1: recorded, and named only when the tool failed).
func PrepareDiagnostics(o Outcome, err error, python string) []Diagnostic {
	return diagnosed("", o, err, python, nil)
}

// diagnosed is PrepareDiagnostics with the output quoted in the form of the build tool, the last lines when tool is "".
func diagnosed(tool string, o Outcome, err error, python string, hider *Redactor) []Diagnostic {
	ds := []Diagnostic{Diagnose(StagePrepare, err)}
	if o.Exit == 0 {
		return ds
	}
	if out := o.Stdout + nl + o.Stderr; ds[0].Name != NoSpace && OutOfSpace(out) {
		ds[0].Name, ds[0].Text = NoSpace, ds[0].Text+"; "+NoSpaceHint
	}
	ds[0].Text += buildSays(tool, o.Stdout+nl+o.Stderr, hider)
	if python != "" {
		for _, l := range NoWheel(o.Stdout+nl+o.Stderr, python) {
			ds = append(ds, Diagnostic{"prepare-no-wheel", StagePrepare, l})
		}
	}
	if n := DeniedNote(o.Denied); n != "" {
		ds = append(ds, Diagnostic{"prepare-denied-hosts", StagePrepare, n})
	}
	return ds
}
