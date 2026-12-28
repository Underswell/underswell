package tdd

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"underswell/internal/product"
)

// The two digests of an approved macOS environment and the comparison of one run's pins with the approved row. Nothing
// calls them yet.

func swiftDigest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// SwiftEnvironmentDigest is the digest of the ordered group-two lines of the pins, one line feed after each line, as sha256: and lowercase
// hex. The per-run lines, the checked lines, the probes and the row's status never enter it.
func SwiftEnvironmentDigest(measured []string) string {
	var b strings.Builder
	for _, line := range measured {
		b.WriteString(line + swiftNL)
	}
	return swiftDigest(b.String())
}

// SwiftIdentityDigest is the digest of the canonical row: its fields in the order of the owner file's columns with the status left out,
// one TAB between them and one line feed at the end. Retiring a row changes neither digest.
func SwiftIdentityDigest(r product.EnvironmentRow) string {
	cells := []string{r.Name, r.EnvironmentDigest, r.ToolchainPath, r.SDKName, r.TestingLibraryVersion, r.TargetPlatform,
		r.GeneralDataRoot, r.VerifyDataRoot, r.GeneralServiceAccount, r.GeneralJobAccount, r.VerifyServiceAccount, r.VerifyJobAccount,
		r.GeneralVolumeUUID, r.VerifyVolumeUUID, r.GeneralOverride, r.VerifyOverride, r.DomainObservations, r.AuthenticatedRoot,
		r.DNSControlName, r.LimitsRef}
	return swiftDigest(strings.Join(cells, string(rune(9))) + swiftNL)
}

// CheckSwiftEnvironment requires the measured lines of a run to give the row's environment digest and the checked lines (the toolchain
// path and the SDK name) to be the row's.
func CheckSwiftEnvironment(r product.EnvironmentRow, p SwiftPins) error {
	switch {
	case len(p.Measured) == 0 || SwiftEnvironmentDigest(p.Measured) != r.EnvironmentDigest:
		return fmt.Errorf("swift environment: the measured lines do not give the environment digest of row %s", r.Name)
	case p.ToolchainPath != r.ToolchainPath:
		return fmt.Errorf("swift environment: toolchain path %q is not %q of row %s", p.ToolchainPath, r.ToolchainPath, r.Name)
	case p.SDKName != r.SDKName:
		return fmt.Errorf("swift environment: SDK name %q is not %q of row %s", p.SDKName, r.SDKName, r.Name)
	}
	return nil
}
