package tdd

// KindAngularExpectedFiles names the Angular lander's input in its refusals.
const KindAngularExpectedFiles = "tdd-angular-expected-files"

// AngularExpectedFiles is the Angular lander's input: expected files, under web/ or elsewhere in the project, and the
// language angular, a field Go's one-step input refuses (as the Angular TDD input refuses expected_files).
type AngularExpectedFiles struct {
	ExpectedFiles
	Language string
}

func (e AngularExpectedFiles) validate() error {
	var ps problems
	if e.Language != "angular" {
		ps.add("language must be angular")
	}
	if err := e.ExpectedFiles.validate(); err != nil {
		ps.add("%v", err)
	}
	return ps.err()
}

// DecodeAngularExpectedFiles reads the input strictly (decode), then checks it.
func DecodeAngularExpectedFiles(raw []byte) (AngularExpectedFiles, error) {
	return decode[AngularExpectedFiles](KindAngularExpectedFiles, raw)
}
