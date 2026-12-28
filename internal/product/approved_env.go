package product

import (
	"fmt"
	"regexp"
	"strings"
)

// EnvironmentRow is one row of the owner file products/approved-remote-environments.tsv: a macOS environment the owner
// approved for remote verification. Its fields are the columns of that file, in the same order, and none is empty.
type EnvironmentRow struct {
	Name, Status, EnvironmentDigest                                      string
	ToolchainPath, SDKName, TestingLibraryVersion, TargetPlatform        string
	GeneralDataRoot, VerifyDataRoot                                      string
	GeneralServiceAccount, GeneralJobAccount                             string
	VerifyServiceAccount, VerifyJobAccount                               string
	GeneralVolumeUUID, VerifyVolumeUUID, GeneralOverride, VerifyOverride string
	DomainObservations, AuthenticatedRoot, DNSControlName, LimitsRef     string
}

// The two states of a row. At most one row is current.
const (
	EnvironmentCurrent = "current"
	EnvironmentRetired = "retired"
)

// environmentColumns are the header of the owner file, in order.
var environmentColumns = []string{
	"name", "status", "environment_digest", "toolchain_path",
	"sdk_name", "testing_library_version", "target_platform", "general_data_root",
	"verify_data_root", "general_service_account", "general_job_account", "verify_service_account",
	"verify_job_account", "general_volume_uuid", "verify_volume_uuid", "general_override",
	"verify_override", "domain_observations", "authenticated_root", "dns_control_name",
	"limits_ref",
}

// fields lists the fields of the row in the order of environmentColumns.
func (r *EnvironmentRow) fields() []*string {
	return []*string{
		&r.Name, &r.Status, &r.EnvironmentDigest, &r.ToolchainPath,
		&r.SDKName, &r.TestingLibraryVersion, &r.TargetPlatform, &r.GeneralDataRoot,
		&r.VerifyDataRoot, &r.GeneralServiceAccount, &r.GeneralJobAccount, &r.VerifyServiceAccount,
		&r.VerifyJobAccount, &r.GeneralVolumeUUID, &r.VerifyVolumeUUID, &r.GeneralOverride,
		&r.VerifyOverride, &r.DomainObservations, &r.AuthenticatedRoot, &r.DNSControlName,
		&r.LimitsRef,
	}
}

// envTab and envNL are built here, so that no escape sequence is needed in the copy below.
const envTab, envNL = string(rune(9)), string(rune(10))

// approvedEnvText is the owner file products/approved-remote-environments.tsv, byte for byte; a check in this package fails when
// they differ. A Go package cannot embed a file above its own directory, so the owner's import copies the file here.
var approvedEnvText = strings.Join([]string{
	"# The macOS environments the owner approved for remote verification (design note 77a, section 2.8).",
	"# This is an owner file: a row comes only with a numbered decision of the owner, entered by an owner import.",
	"# internal/product/approved_env.go holds the same bytes in code, and a check fails when they differ.",
	"# The file starts with the header only. A row is added after the first measured evidence exists, and at most one row is current.",
	"#",
	"# One row per line, fields separated by single TABs, none empty. status is current or retired.",
	"# environment_digest is sha256: and 64 lowercase hex digits. The first column of a row is its unique name.",
	strings.Join(environmentColumns, envTab),
}, envNL) + envNL

var (
	envNameRE   = regexp.MustCompile("^[a-z][a-z0-9-]{0,62}$")
	envDigestRE = regexp.MustCompile("^sha256:[0-9a-f]{64}$")
)

// parseEnvironmentRow reads one row: one TAB between the fields, none empty, no space at either end of a field, printable ASCII only.
func parseEnvironmentRow(line string) (EnvironmentRow, error) {
	var r EnvironmentRow
	cells, f := strings.Split(line, envTab), r.fields()
	if len(cells) != len(f) {
		return r, fmt.Errorf("%d fields, want %d", len(cells), len(f))
	}
	for i, c := range cells {
		if c == "" || strings.TrimSpace(c) != c {
			return r, fmt.Errorf("%s is empty or has a space at an end", environmentColumns[i])
		}
		for j := 0; j < len(c); j++ {
			if c[j] < 0x20 || c[j] > 0x7e {
				return r, fmt.Errorf("%s holds a byte that is not printable ASCII", environmentColumns[i])
			}
		}
		*f[i] = c
	}
	switch {
	case !envNameRE.MatchString(r.Name):
		return r, fmt.Errorf("name %q is not 1 to 63 lowercase letters, digits or hyphens, starting with a letter", r.Name)
	case r.Status != EnvironmentCurrent && r.Status != EnvironmentRetired:
		return r, fmt.Errorf("status %q is neither current nor retired", r.Status)
	case !envDigestRE.MatchString(r.EnvironmentDigest):
		return r, fmt.Errorf("environment_digest is not sha256: and 64 lowercase hex digits")
	}
	return r, nil
}

// ParseEnvironments reads the text of the owner file: comment lines (#), the header line exactly once and first, then one row per line.
// The text ends with one line feed and has no empty line; names are unique; at most one row is current (none is accepted).
func ParseEnvironments(text string) ([]EnvironmentRow, error) {
	if !strings.HasSuffix(text, envNL) {
		return nil, fmt.Errorf("the text does not end with a line feed")
	}
	var rows []EnvironmentRow
	seen, current, header := map[string]bool{}, 0, false
	for n, line := range strings.Split(strings.TrimSuffix(text, envNL), envNL) {
		switch {
		case strings.HasPrefix(line, "#"):
		case !header:
			if line != strings.Join(environmentColumns, envTab) {
				return nil, fmt.Errorf("line %d is not the header", n+1)
			}
			header = true
		default:
			r, err := parseEnvironmentRow(line)
			if err != nil {
				return nil, fmt.Errorf("line %d: %w", n+1, err)
			}
			if seen[r.Name] {
				return nil, fmt.Errorf("line %d: the name %q is used twice", n+1, r.Name)
			}
			seen[r.Name] = true
			if r.Status == EnvironmentCurrent {
				current++
			}
			rows = append(rows, r)
		}
	}
	if !header {
		return nil, fmt.Errorf("the header line is missing")
	}
	if current > 1 {
		return nil, fmt.Errorf("%d rows are current, at most one may be", current)
	}
	return rows, nil
}

// ApprovedEnvironments returns the rows of the compiled copy, in the file's order.
func ApprovedEnvironments() ([]EnvironmentRow, error) { return ParseEnvironments(approvedEnvText) }

// CurrentEnvironment returns the one current row of the compiled copy; ok is false when none is current. A copy that does not parse,
// or that has more than one current row, is an error.
func CurrentEnvironment() (row EnvironmentRow, ok bool, err error) {
	rows, err := ApprovedEnvironments()
	if err != nil {
		return EnvironmentRow{}, false, err
	}
	row, ok = currentOf(rows)
	return row, ok, nil
}

func currentOf(rows []EnvironmentRow) (EnvironmentRow, bool) {
	for _, r := range rows {
		if r.Status == EnvironmentCurrent {
			return r, true
		}
	}
	return EnvironmentRow{}, false
}
