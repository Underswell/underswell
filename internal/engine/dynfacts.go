package engine

import (
	"context"
	"fmt"

	"underswell/internal/prep"
	"underswell/internal/product"
)

// TaskFacts are what the console's task context shows of a project before a task is created: the refusal a create would
// give, or the build tool, the base the policy gives, the declarations read and the notices (the .NET Framework notice
// among them), and the trust of the images (the policy's, or the level of the setting of an image host).
type TaskFacts struct {
	Ecosystem, BuildTool, Base, Trust, Refusal string
	Declared, Notices                          []string
}

// Facts resolves the project whose tree is src for a product that names only an image profile; FactsOf is the general form.
func (d *Dynamic) Facts(ctx context.Context, src TreeSource, profile string) (TaskFacts, bool) {
	return d.FactsOf(ctx, src, product.Product{ImageProfile: profile})
}

// FactsOf resolves the project whose tree is src for the product p, as a create would. A product this server does not route has
// no facts: its image is the server's.
func (d *Dynamic) FactsOf(ctx context.Context, src TreeSource, p product.Product) (TaskFacts, bool) {
	eco := d.route(p)
	if eco == "" {
		return TaskFacts{}, false
	}
	pl, err := PlanFor(ctx, d.Policy, d.Trees, src, eco)
	if err != nil {
		return TaskFacts{Ecosystem: eco, Trust: "policy", Refusal: refuse(prep.Diagnose(prep.StageResolve, err)).Error()}, true
	}
	t, err := d.consult(ctx, pl)
	if err != nil {
		return TaskFacts{Ecosystem: eco, Trust: "policy", Refusal: refuse(prep.Diagnose(prep.StageResolve, err)).Error()}, true
	}
	f := TaskFacts{Ecosystem: eco, BuildTool: pl.Build.Tool, Base: pl.Base.Ref, Trust: t.Level, Declared: []string{}, Notices: []string{}}
	for _, x := range pl.Declared {
		f.Declared = append(f.Declared, fmt.Sprintf("%s %s (%s:%d)", x.What, x.Value, x.File, x.Line))
	}
	for _, n := range pl.Notices {
		f.Notices = append(f.Notices, n.String())
	}
	return f, true
}
