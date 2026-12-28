package tdd

import "underswell/internal/product"

// Products is the TDD set: the one-step product and the three-phase workflow, then the workflow of each registered
// language profile (G4: Java; 291: Rust, C#; 296: Kotlin, Python, React; 2026-12-08-298 Q-P1 (a): Angular, on the
// production image), then the one-step Angular lander and the one-step Rust lander, then the one-step landers: Java,
// Kotlin, C#, Python, React.
func Products() product.Set {
	return product.Set{Product(), Workflow(), Java().Workflow(), Rust().Workflow(), CSharp().Workflow(), Kotlin().Workflow(),
		Python().Workflow(), React().Workflow(), Angular().Workflow(),
		AngularLander(), RustLander(),
		JavaLander(), KotlinLander(), CSharpLander(), PythonLander(), ReactLander()}
}
