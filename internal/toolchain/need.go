package toolchain

import (
	"regexp"
	"strconv"
	"strings"
)

// Need is the version one ecosystem asks of the toolchain policy: at least Version, or exactly Version when Exact,
// and the declaration it comes from. The zero Need means nothing was declared: the policy's default applies.
type Need struct {
	Ecosystem, What, Version string
	Exact                    bool
	From                     Declared
}

var (
	jdkForm = regexp.MustCompile("^(?:1[.])?([0-9]+)(?:[.][0-9]+)*(?:[^0-9.][^ ]*)?$")
	sdkForm = regexp.MustCompile("^([0-9]+)[.][0-9]+[.][0-9]+")
)

// JDK is the JDK major a JVM project needs: exactly its Gradle toolchain or its .java-version or .sdkmanrc pin, which
// must agree, and never below the highest release, source or target its compiler gets; else at least that highest.
func JDK(ds []Declared) (Need, error) {
	var need Need
	for _, d := range ds {
		if d.Ecosystem != "jvm" || !strings.HasPrefix(d.What, "jdk") || strings.HasSuffix(d.What, "sha256") {
			continue
		}
		m := jdkForm.FindStringSubmatch(d.Value)
		if m == nil {
			return Need{}, &Refusal{"the JDK " + d.Value, d.File, d.Line, "it is not a JDK version number"}
		}
		n, _ := strconv.Atoi(m[1])
		have, _ := strconv.Atoi(need.Version)
		exact := d.What != "jdk"
		switch {
		case exact && need.Exact && n != have, exact && !need.Exact && n < have, !exact && need.Exact && n > have:
			return Need{}, &Refusal{"the JDK " + d.Value, d.File, d.Line, "it does not agree with the JDK " + need.Version + " of " + need.From.at()}
		case exact && !need.Exact, !exact && !need.Exact && n > have:
			need = Need{"jvm", "jdk", m[1], exact, d}
		}
	}
	return need, nil
}

// SDK is the .NET SDK major a project needs: at least the highest of the root global.json's major and of its netN.0 target
// frameworks. netstandard and .NET Framework targets add none: their reference packs come from NuGet.
func SDK(ds []Declared) (Need, error) {
	var need Need
	pin, _ := RootSDK(ds)
	for _, d := range ds {
		major := 0
		switch {
		case d.Ecosystem == "dotnet" && d == pin:
			m := sdkForm.FindStringSubmatch(d.Value)
			if m == nil {
				return Need{}, &Refusal{"the .NET SDK " + d.Value, d.File, d.Line, "it is not an SDK version such as 10.0.100"}
			}
			major, _ = strconv.Atoi(m[1])
		case d.Ecosystem == "dotnet" && d.What == "target-framework":
			major, _, _ = Framework(d.Value)
		}
		if have, _ := strconv.Atoi(need.Version); major > have {
			need = Need{"dotnet", "sdk", strconv.Itoa(major), false, d}
		}
	}
	return need, nil
}
