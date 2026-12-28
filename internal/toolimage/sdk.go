package toolimage

import (
	"regexp"
	"slices"
	"strconv"

	"underswell/internal/toolchain"
)

// sdkForm is an SDK version as dotnet reads it (global.json's version or the SDK's own): major, minor and a third number
// of one to three digits without a leading zero that is the feature band times 100 plus the patch (10.0.405 is band 4,
// patch 5; the short 10.0.0 is band 0, patch 0). A pre-release or build suffix does not match.
var sdkForm = regexp.MustCompile("^([0-9]+)[.]([0-9]+)[.](0|[1-9][0-9]{0,2})$")

// same is, per rollForward policy, how many leading fields of the SDK version must equal global.json's.
var same = map[string]int{"disable": 4, "": 3, "patch": 3, "latestPatch": 3, "feature": 2, "latestFeature": 2,
	"minor": 1, "latestMinor": 1, "major": 0, "latestMajor": 0}

func sdkParts(v string) []int {
	m := sdkForm.FindStringSubmatch(v)
	if m == nil {
		return nil
	}
	n := make([]int, 3)
	for i := range n {
		var err error
		if n[i], err = strconv.Atoi(m[i+1]); err != nil {
			return nil
		}
	}
	return []int{n[0], n[1], n[2] / 100, n[2] % 100}
}

// CheckSDK checks the composed image's SDK, as its probe reads it, against global.json: with sdk.version, the SDK
// must be at least that version and equal in the fields its rollForward keeps (latestPatch when it names none). A
// mismatch is a named refusal that names both versions.
func CheckSDK(ds []toolchain.Declared, have string) error {
	want, roll := toolchain.RootSDK(ds)
	if want.Value == "" {
		return nil
	}
	w, h := sdkParts(want.Value), sdkParts(have)
	n, known := same[roll]
	if w == nil || h == nil || !known || !slices.Equal(w[:n], h[:n]) || slices.Compare(h, w) < 0 {
		return &toolchain.Refusal{What: "the SDK " + want.Value, File: want.File, Line: want.Line,
			Why: "global.json (rollForward " + roll + ") does not accept the image's SDK " + have}
	}
	return nil
}
