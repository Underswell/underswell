package toolchain

import "regexp"

var toolForm = regexp.MustCompile("^[0-9]+([.][0-9]+){1,2}$")

// Tool is the version of the JVM build tool (maven or gradle) a project needs: its wrapper's, else its .sdkmanrc's,
// which must agree, else def, the policy's default. A preview is refused, and Maven's version must lie in every range
// of the enforcer's requireMavenVersion. sum is the wrapper's distributionSha256Sum: recorded, never required.
func Tool(tool string, ds []Declared, def string) (need Need, sum string, err error) {
	for _, d := range ds {
		switch {
		case d.Ecosystem != "jvm":
		case d.What == tool+"-sha256":
			sum = d.Value
		case d.What == tool && !toolForm.MatchString(d.Value):
			return Need{}, "", &Refusal{"the " + tool + " " + d.Value, d.File, d.Line, "it is not a released version (previews are denied)"}
		case d.What == tool && need.Version != "" && need.Version != d.Value:
			return Need{}, "", &Refusal{"the " + tool + " " + d.Value, d.File, d.Line, "it does not agree with the " + tool + " " + need.Version + " of " + need.From.at()}
		case d.What == tool && need.Version == "":
			need = Need{"jvm", tool, d.Value, true, d}
		}
	}
	from := "from " + need.From.at()
	if need.Version == "" {
		need, from = Need{"jvm", tool, def, true, Declared{}}, "the policy's default"
	}
	for _, d := range ds {
		if tool != "maven" || d.What != "maven-range" {
			continue
		}
		in, ok := inRange(need.Version, d.Value)
		if !ok {
			return Need{}, "", &Refusal{"the Maven range " + d.Value, d.File, d.Line, "it is not a Maven version range Underswell reads"}
		}
		if !in {
			return Need{}, "", &Refusal{"the Maven range " + d.Value, d.File, d.Line, "Maven " + need.Version + " (" + from + ") is outside it"}
		}
	}
	return need, sum, nil
}
