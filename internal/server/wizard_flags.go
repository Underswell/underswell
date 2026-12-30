package server

import (
	"flag"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// wizardFlags are all the flags --wizard takes: no project, engine, runtime or sandbox flag. The first three after
// --wizard itself are refused without it.
var wizardFlags = []string{"wizard", "wizard-code-sha256", "wizard-code-expires", "wizard-refusal", "listen", "pg-host",
	"wizard-providers", "wizard-start", "pg-port", "pg-database", "pg-auth-password-file", "totp-key-file", "console-bundle-dir", "console-bundle-digest"}

var codeHash = regexp.MustCompile("^[0-9a-f]{64}$")

// WizardOptions is --wizard, the web setup wizard's composition with no project. WizardCodeSHA256 and
// WizardCodeExpires are the setup code's hash and expiry, both or neither; WizardRefusal is the installer's last
// refusal; WizardProviders names the connected providers, separated by commas. WizardStart is the console's page,
// for which no installer waits: it takes no code and no refusal.
type WizardOptions struct {
	Wizard, WizardStart             bool
	WizardCodeSHA256, WizardRefusal string
	WizardProviders                 string
	WizardCodeExpires               time.Time
}

// wizardFlagsOn defines the wizard's own flags and answers the expiry's text.
func wizardFlagsOn(fs *flag.FlagSet, w *WizardOptions) *string {
	fs.BoolVar(&w.Wizard, "wizard", false, "")
	fs.BoolVar(&w.WizardStart, "wizard-start", false, "")
	fs.StringVar(&w.WizardCodeSHA256, "wizard-code-sha256", "", "")
	fs.StringVar(&w.WizardRefusal, "wizard-refusal", "", "")
	fs.StringVar(&w.WizardProviders, "wizard-providers", "", "")
	return fs.String("wizard-code-expires", "", "")
}

// refuseWizardFlags refuses the wizard's own flags on a server with a project.
func refuseWizardFlags(fs *flag.FlagSet) error {
	var err error
	fs.Visit(func(f *flag.Flag) {
		if err == nil && strings.HasPrefix(f.Name, "wizard") {
			err = fmt.Errorf("--%s needs --wizard", f.Name)
		}
	})
	return err
}
