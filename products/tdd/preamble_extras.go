package tdd

import (
	"slices"
	"strings"
)

// extras are the sentences a preamble adds to the text. Each is advice: the gates do not depend on it, so an input
// whose preamble fitted without them is never refused for them. checks is not advice: the product requires it, the
// bound never drops it and an input it no longer fits beside is refused.
type extras struct{ readBack, titles, others, files, green, rule, checks string }

// extrasFor are the sentences of one phase of a task with input in.
func extrasFor(phase Phase, in Input) extras {
	language := languageOf(in)
	rule := ruleFor(language)
	checks := ""
	if language == "java" || language == "kotlin" {
		checks = mavenChecks
	}
	if phase == Analyst {
		return extras{checks: checks, readBack: ownName(language, in.RequiredTest), rule: " " + rule.analyst,
			titles: " Test titles must be the same on every run too, and the tests print nothing for debugging.",
			others: " Only the required test and its cases may fail; never skip it, a baseline test or any in your files (skip, only, todo, xfail)."}
	}
	x := extras{checks: checks, others: " Skip only what the Analyst's run did."}
	if phase == Developer {
		x.others = " No test may fail; skip only what the Analyst's run did."
	}
	if rule.green != "" {
		x.green = " " + rule.green
	}
	if rule.protected != "" && holdsDirectory(in.Implementation) {
		x.files = filesSentence(rule.protected)
	}
	return x
}

// mavenChecks tells a phase of a Maven build which checks do not run here.
const mavenChecks = " Underswell does not run this project's licence, format or style checks (apache-rat, license, spotless, checkstyle); " +
	"its CI does. Follow the header and format of the neighbouring files."

// filesSentence is the later phases' sentence on the files that may not change, with examples of the build.
func filesSentence(examples string) string {
	return " Under a directory there, do not create or change a test report or any configuration, lock, build or control file of the project (for example " + examples + ")."
}

// gradleProtected are the examples of a Gradle build, which replace the language's Maven ones.
var gradleProtected = map[string]string{
	"java":   "build.gradle, settings.gradle or gradle.properties",
	"kotlin": "build.gradle.kts, settings.gradle.kts or gradle/",
}

// gradleExtrasFor are extrasFor for an attempt that builds with Gradle.
func gradleExtrasFor(phase Phase, in Input) extras {
	x := extrasFor(phase, in)
	x.checks = ""
	if phase == Analyst {
		x.rule += gradleRedRule
	}
	if x.files != "" {
		x.files = filesSentence(gradleProtected[languageOf(in)])
	}
	return x
}

// holdsDirectory reports whether an implementation path is a directory, under which new files can be made.
func holdsDirectory(paths []string) bool {
	return slices.ContainsFunc(paths, func(p string) bool { return strings.HasSuffix(p, "/") })
}

// fit renders the preamble with every sentence of x and, while it is over MaxPreambleBytes, drops them one at a time
// in this order; how a test must fail goes last. The notice of the checks that do not run is not among them.
func fit(x extras, render func(extras) string) string {
	text := render(x)
	for _, s := range []*string{&x.readBack, &x.files, &x.titles, &x.others, &x.green, &x.rule} {
		if len(text) <= MaxPreambleBytes {
			break
		}
		*s = ""
		text = render(x)
	}
	return text
}
