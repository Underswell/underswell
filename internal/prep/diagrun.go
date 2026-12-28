package prep

import (
	"strconv"
)

// Diagnostics are PrepareDiagnostics of a failed preparation of this run: the output quoted in the form of the run's
// build tool, a note on the data files left out, and every text redacted once more after it is formatted, with the
// redactor of the recipe's output, so that no value that a cut or a join has put together is shown.
func (r Run) Diagnostics(o Outcome, err error, python string) []Diagnostic {
	hider, herr := NewRedactor(r.Secrets, r.Pairs)
	if herr != nil { // a value that cannot be hidden: no output is quoted
		hider, o.Stdout, o.Stderr = &Redactor{}, "", ""
	}
	ds := diagnosed(r.In.Tool, o, err, python, hider)
	if len(r.LeftOut) > 0 {
		ds = append(ds, Diagnostic{"prepare-files-left-out", StagePrepare, leftText(r.LeftOut, hider)})
	}
	for i := range ds {
		ds[i].Text = string(hider.Redact([]byte(ds[i].Text)))
	}
	return ds
}

// leftText names the files left out, redacted: as many as fit in the bound of a quote, then how many more.
func leftText(left []string, hider *Redactor) string {
	more := func(n int) string {
		if n == 0 {
			return ""
		}
		return " and " + strconv.Itoa(n) + " more"
	}
	t := "the preparation did not give Gradle these data files: "
	for i, l := range left {
		add := string(hider.Redact([]byte(l)))
		if i > 0 {
			add = ", " + add
		}
		if len(t)+len(add)+len(more(len(left)-i-1)) > quoteBytes {
			return t + more(len(left)-i)
		}
		t += add
	}
	return t
}
