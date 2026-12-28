package engine

import (
	"strconv"
	"strings"

	"underswell/internal/toolchain"
	"underswell/internal/toolimage"
)

// dotnetNeed is what to ask the policy for a .NET project, from need, the SDK its global.json and targets ask for.
// Without an SDK pin the policy's default is taken (the zero Need) when it is not below the newest target: an SDK
// builds the older targets, and their runtime images run them. A pin below the lowest SDK the policy allows takes the
// default too when global.json accepts it (CheckSDK, which judges the composed image again), and is refused here,
// before any image work, when it does not.
func dotnetNeed(pol *toolchain.Policy, ds []toolchain.Declared, need toolchain.Need) (toolchain.Need, error) {
	def, err := pol.Base("dotnet", toolchain.Need{})
	if err != nil {
		return need, err
	}
	pin, roll := toolchain.RootSDK(ds)
	if pin.Value != "" {
		lowest := dotnetLowest(pol)
		if major, _, _ := strings.Cut(pin.Value, "."); number(major) >= lowest {
			return need, nil
		}
		if have := def.Version + ".0.100"; toolimage.CheckSDK(ds, have) != nil {
			return need, &toolchain.Refusal{What: "the .NET SDK " + pin.Value + " of global.json", File: pin.File, Line: pin.Line,
				Why: "Underswell builds with the .NET SDK " + strings.Join(pol.Versions("dotnet"), ", ") + " only: " + dotnetAdvice(roll)}
		}
	}
	if number(need.Version) <= number(def.Version) {
		return toolchain.Need{}, nil
	}
	return need, nil
}

// dotnetAdvice names the settings of global.json that refuse the SDKs of the images: the version alone when rollForward
// is latestMajor, which dotnet takes without a version; both when it is major, which needs one; else both. It names no
// SDK version: which one an image holds is not known here.
func dotnetAdvice(roll string) string {
	const released = "sdk.version is not a released SDK version: set it to a released version of one of these, or remove "
	switch roll {
	case "latestMajor":
		return released + "it"
	case "major":
		return released + "both sdk.version and sdk.rollForward"
	}
	return "sdk.version and sdk.rollForward (latestPatch when not set) together accept none of them: " +
		"change both, with sdk.rollForward latestMajor, or remove both"
}

// runnerRefusal refuses the runner that the SDK 10 takes from the root global.json and the observer cannot read,
// before any preparation. An older SDK does not take it from there.
func runnerRefusal(ds []toolchain.Declared, sdk string) error {
	for _, d := range ds {
		if d.What == "runner" && number(sdk) >= 10 && strings.EqualFold(d.Value, "Microsoft.Testing.Platform") {
			return &toolchain.Refusal{What: "the runner " + d.Value + " of global.json", File: d.File, Line: d.Line,
				Why: "with the .NET SDK " + sdk + " dotnet runs the project with it, and Underswell's observer needs VSTest"}
		}
	}
	return nil
}

// dotnetLowest is the lowest SDK major the policy allows.
func dotnetLowest(pol *toolchain.Policy) int {
	low := 0
	for _, v := range pol.Versions("dotnet") {
		if n := number(v); low == 0 || n < low {
			low = n
		}
	}
	return low
}

// number is a major version's value, and 0 for none.
func number(v string) int {
	n, _ := strconv.Atoi(v)
	return n
}
