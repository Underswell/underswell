package openjudge

import (
	"slices"

	"underswell/internal/openimage"
)

// evidence: the cases are of a report of this run at the named place.
func (j *Judge) evidence(c openimage.Counts, cases []openimage.Case) bool {
	return j.c.Report != "" && !c.Elsewhere && !c.Unfit && len(cases) > 0
}

// unfit says that the named report of this run declares totals that are not those of its cases.
func (j *Judge) unfit(c openimage.Counts) bool {
	return j.c.Report != "" && !c.Elsewhere && c.Unfit
}

// retried says that a report names a case that was run again.
func retried(all []openimage.Case) bool {
	return slices.ContainsFunc(all, func(c openimage.Case) bool { return c.Retried })
}
