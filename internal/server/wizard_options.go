package server

import (
	"errors"
	"flag"
	"fmt"
	"slices"
	"strings"
	"time"

	"underswell/internal/wizard"
)

// parseWizard checks the flags of the wizard composition. An error never quotes a value.
func parseWizard(fs *flag.FlagSet, o Options, w *WizardOptions, expires string) error {
	var err error
	fs.Visit(func(f *flag.Flag) {
		if err == nil && !slices.Contains(wizardFlags, f.Name) {
			err = fmt.Errorf("--%s is not taken with --wizard", f.Name)
		}
	})
	if err != nil {
		return err
	}
	for _, f := range []struct{ name, value string }{
		{"--pg-auth-password-file", o.AuthPasswordFile}, {"--totp-key-file", o.TOTPKeyFile},
		{"--console-bundle-dir", o.ConsoleBundleDir}, {"--console-bundle-digest", o.ConsoleBundleDigest},
	} {
		if f.value == "" {
			return fmt.Errorf("%s is required", f.name)
		}
	}
	if err := o.checkConsoleBundle(); err != nil {
		return err
	}
	switch {
	case w.WizardStart && w.WizardRefusal != "":
		return errors.New("--wizard-start is not taken with --wizard-refusal")
	case (w.WizardCodeSHA256 == "") != (expires == ""):
		return errors.New("--wizard-code-sha256 and --wizard-code-expires go together")
	case w.WizardCodeSHA256 != "" && !codeHash.MatchString(w.WizardCodeSHA256):
		return errors.New("--wizard-code-sha256 must be 64 lowercase hex digits")
	case w.WizardRefusal != "" && !slices.Contains(wizard.Refusals, w.WizardRefusal):
		return errors.New("--wizard-refusal is not a refusal of the installer")
	}
	if _, err := wizard.ParseProviders(w.WizardProviders); err != nil {
		return errors.New("--wizard-providers: " + err.Error())
	}
	if expires != "" {
		at, err := time.Parse(time.RFC3339, expires)
		if err != nil || !strings.HasSuffix(expires, "Z") {
			return errors.New("--wizard-code-expires must be an RFC 3339 time in UTC")
		}
		w.WizardCodeExpires = at
	}
	return nil
}
